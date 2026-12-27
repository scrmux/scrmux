package webservice

import (
	"context"
	"crypto/tls"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"scrmux/auth"
	appauth "scrmux/auth"
	"scrmux/config"
	"scrmux/consts"
	db "scrmux/database"
	"scrmux/nexus"
	scrmcp "scrmux/webservice/mcp"

	"github.com/gin-gonic/gin"
)

type WebMaster struct {
	Nexus        *nexus.Nexus
	ShareManager *ShareManager
	MCPManager   *scrmcp.MCPManager

	serverMu   sync.Mutex
	httpServer *http.Server
	closed     bool

	trustedProxyPrefixes []netip.Prefix
	globalUnlockFailures []time.Time
	globalLockUntil      time.Time
	lastUnlockCleanup    time.Time
	UnlockAttemptRecords map[string]UnlockAttemptRecord
	pinMu                sync.RWMutex
	jwtSecret            []byte
	authService          *appauth.Service
	authMu               sync.Mutex

	configStore         *config.Store
	router              *gin.Engine
	devicesConnected    map[string]db.DeviceInfo
	devicesDiscovered   map[string]db.DeviceInfo
	devicesDiscoveredMu sync.RWMutex
	pauseDiscovery      bool
	staticFS            fs.FS
}

func New(cfgStore *config.Store, staticFS fs.FS) *WebMaster {
	n := nexus.NewNexus(cfgStore)
	wm := &WebMaster{
		configStore:          cfgStore,
		devicesDiscovered:    make(map[string]db.DeviceInfo),
		staticFS:             staticFS,
		UnlockAttemptRecords: make(map[string]UnlockAttemptRecord),
		authService:          auth.NewService(cfgStore.Get().JWTSecret),
		Nexus:                n,
		ShareManager:         NewShareManager(),
		MCPManager:           scrmcp.NewMCPServer(n),
	}
	secret := cfgStore.Get().JWTSecret
	if secret == "" {
		secret = time.Now().String()
	}
	wm.jwtSecret = []byte(secret)
	return wm
}

func mustSubFS(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		log.Fatalf("Failed to mount embedded FS %q: %v", dir, err)
	}
	return sub
}

func (wm *WebMaster) setRouter() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")

	r := gin.Default()
	if err := wm.configureTrustedProxies(r); err != nil {
		log.Fatalf("Failed to configure trusted proxies: %v", err)
	}

	wm.registerStaticRoutes(r)
	wm.registerPublicRoutes(r)
	wm.registerAuthedRoutes(r)

	wm.router = r
}

// 静态资源、健康检查与根跳转（无鉴权）
func (wm *WebMaster) registerStaticRoutes(r *gin.Engine) {
	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "pong over HTTPS"})
	})
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/console")
	})

	staticSub := mustSubFS(wm.staticFS, "static")
	r.StaticFS("/static", http.FS(staticSub))

	r.GET("/site.webmanifest", func(c *gin.Context) {
		c.FileFromFS("static/favicon/site.webmanifest", http.FS(wm.staticFS))
	})
	r.GET("/favicon.ico", func(c *gin.Context) {
		c.FileFromFS("static/favicon/favicon.ico", http.FS(wm.staticFS))
	})

	consoleFS := mustSubFS(wm.staticFS, "console")
	consoleAssetsFS := mustSubFS(consoleFS, "assets")
	consoleAssetsServer := http.StripPrefix("/assets/", http.FileServer(http.FS(consoleAssetsFS)))

	// 公开挂载 Vite 构建出的带 hash 静态资源（供 /login /setup /unlock /console 共用）
	r.GET("/assets/*filepath", func(c *gin.Context) {
		rel := strings.TrimPrefix(c.Param("filepath"), "/")
		info, err := fs.Stat(consoleAssetsFS, rel)
		if err != nil || info.IsDir() {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		consoleAssetsServer.ServeHTTP(c.Writer, c.Request)
	})
}

// 公开页面、分享入口、外部 MCP 与登录/初始化 API（无 HybridAuthMiddleware）
func (wm *WebMaster) registerPublicRoutes(r *gin.Engine) {
	// Auth SPA 入口
	r.GET("/setup", wm.serveConsoleIndex)
	r.GET("/unlock", wm.serveConsoleIndex)
	r.GET("/login", wm.serveConsoleIndex)

	// 分享观看入口
	shared := r.Group("/shared")
	{
		shared.GET("/screen", func(c *gin.Context) {
			c.FileFromFS("shared.html", http.FS(wm.staticFS))
		})
		shared.GET("/screen/ws", wm.handleSharedScreenWS)
	}

	// 独立 MCP 入口（使用 mcpAuthMiddleware）
	r.Any("/mcp", wm.mcpAuthMiddleware(), gin.WrapH(wm.MCPManager.HttpHandler))

	// 公开认证 API
	publicAPI := r.Group("/api")
	{
		publicAPI.POST("/unlock", wm.handleUnlock)
		publicAPI.POST("/login", wm.handleLogin)
		publicAPI.POST("/setup", wm.handleSetup)

		passkey := publicAPI.Group("/passkey/login")
		{
			passkey.POST("/begin", wm.handlePasskeyLoginBegin)
			passkey.POST("/finish", wm.handlePasskeyLoginFinish)
		}
	}
}

// 需要登录态的页面与 API（显式挂在 authed group，不再污染 Engine 根中间件）
func (wm *WebMaster) registerAuthedRoutes(r *gin.Engine) {
	authed := r.Group("")
	authed.Use(wm.HybridAuthMiddleware())

	// Console SPA
	console := authed.Group("/console")
	{
		console.GET("", wm.serveConsoleIndex)
		console.GET("/*filepath", wm.serveConsoleIndex)
	}

	// 串流页面与会话级操作
	screen := authed.Group("/screen")
	{
		screen.GET("/:remoteuuid", func(c *gin.Context) {
			c.FileFromFS("screen.html", http.FS(wm.staticFS))
		})
		screen.GET("/ws", wm.handleScreenWS)
		screen.POST("/generate-share", MasterAdvancedMiddleware(wm.Nexus), wm.handleGenerateShare)
	}

	wm.registerAPIRoutes(authed.Group("/api"))
}

func (wm *WebMaster) registerAPIRoutes(api *gin.RouterGroup) {
	// 会话与引导信息（Demo 模式可用）
	api.GET("/console/bootstrap", wm.handleConsoleBootstrap)
	api.GET("/system/info", wm.handleSystemInfo)
	api.POST("/logout", wm.handleLogout)
	api.Any("/mcp", MasterAdvancedMiddleware(wm.Nexus), gin.WrapH(wm.MCPManager.HttpHandler))

	// 设备基础信息（Demo 模式可用）
	device := api.Group("/device")
	{
		device.GET("/list", wm.handleListDevices)
		device.GET("/configDescription", wm.handleDeviceConfigDescription)
		device.GET("/streaming/status", wm.handleDeviceStreamingStatus)
		// 后续预留：设备串流开始/结束实时通知 WebSocket
		// device.GET("/events", wm.handleDeviceEventsWS)
	}

	if consts.DEMO_MODE {
		return
	}
	serverCfg := api.Group("/config", wm.denyPINLogin())
	{
		serverCfg.GET("", wm.handleGetConfig)
		serverCfg.POST("", wm.handleUpdateConfig)
		serverCfg.POST("/mcp-secret/rotate", wm.handleRotateMCPSecret)
	}

	api.GET("/auth/status", wm.handleAuthStatus)

	// 设备变更操作
	device.POST("/remove", wm.handleRemoveDevice)
	device.POST("/updateDisplayName", wm.handleUpdateDeviceDisplayName)

	// 账户安全（PIN 登录禁止修改管理员账户）
	account := api.Group("/account", wm.denyPINLogin())
	{
		account.GET("", wm.handleAccount)
		account.POST("/password", wm.handleAccountPassword)
		account.POST("/password-enabled", wm.handlePasswordEnabled)
		account.POST("/passkey/begin", wm.handlePasskeyRegistrationBegin)
		account.POST("/passkey/finish", wm.handlePasskeyRegistrationFinish)
		account.POST("/passkey/delete", wm.handlePasskeyDelete)
	}
	// PIN 用户存储独立管理，保持在 denyPINLogin() 之外
	api.Any("/account/storage", wm.handleAccountStorage)

	// VNC
	vnc := api.Group("/vnc")
	{
		vnc.POST("/create", wm.handleCreateVncDevice)
	}

	// GameStream
	gamestream := api.Group("/gamestream")
	{
		gamestream.GET("/discover", wm.handleGameStreamDiscover)
		gamestream.POST("/pair", wm.handleGameStreamPair)
	}

	// Android（配对连接 + 需要主控高级权限的会话接口）
	android := api.Group("/android")
	{
		android.POST("/discover", wm.handleAndroidDiscover)
		android.POST("/pair", wm.handleAndroidPair)
		android.POST("/qr", wm.handleAndroidQR)
		android.POST("/qr/pair", wm.handleAndroidQRPair)
		android.POST("/connect", wm.handleAndroidConnect)

		advanced := android.Group("", MasterAdvancedMiddleware(wm.Nexus))
		{
			advanced.POST("/pushfile", wm.handleAndroidPushFile)
			advanced.GET("/shell", wm.ServeAndroidShellWS)
			advanced.GET("/listapps", wm.handleAndroidListApps)
			advanced.GET("/listfiles", wm.handleAndroidListFiles)
			advanced.GET("/downloadfile", wm.handleAndroidDownloadFile)
		}
	}
}

func (wm *WebMaster) Serve(listen string, tlsOn bool, tlsHostname string) {
	wm.setRouter()
	srv := &http.Server{
		Addr:              listen,
		Handler:           wm.router,
		ReadHeaderTimeout: 10 * time.Second,
	}
	wm.serverMu.Lock()
	if wm.closed {
		wm.serverMu.Unlock()
		return
	}
	wm.httpServer = srv
	wm.serverMu.Unlock()

	var err error
	if tlsOn {
		cert, certErr := loadOrGenerateCert(tlsHostname)
		if certErr != nil {
			log.Fatalf("Failed to generate or load TLS certificate: %v", certErr)
		}
		srv.TLSConfig = &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{cert},
		}
		err = srv.ListenAndServeTLS("", "")
	} else {
		log.Printf("Starting server without TLS on %s", listen)
		err = srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func (wm *WebMaster) Close() {
	wm.serverMu.Lock()
	if wm.closed {
		wm.serverMu.Unlock()
		return
	}
	wm.closed = true
	srv := wm.httpServer
	wm.httpServer = nil
	wm.serverMu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("HTTP server graceful shutdown failed, forcing close: %v", err)
			_ = srv.Close()
		}
	}

	if wm.Nexus != nil {
		if err := wm.Nexus.Close(); err != nil {
			log.Printf("Failed to close Nexus: %v", err)
		}
	}
}
