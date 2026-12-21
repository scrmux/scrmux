package webservice

import (
	"crypto/tls"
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

	pin                  string
	trustedIPs           []string
	trustedProxyPrefixes []netip.Prefix
	globalUnlockFailures []time.Time
	globalLockUntil      time.Time
	lastUnlockCleanup    time.Time
	UnlockAttemptRecords map[string]UnlockAttemptRecord
	pinMu                sync.RWMutex
	jwtSecret            []byte
	authService          *appauth.Service
	authMu               sync.Mutex

	config              WebMasterConfig
	router              *gin.Engine
	devicesConnected    map[string]db.DeviceInfo
	devicesDiscovered   map[string]db.DeviceInfo
	devicesDiscoveredMu sync.RWMutex
	pauseDiscovery      bool
	staticFS            fs.FS
}

func New(config WebMasterConfig, staticFS fs.FS) *WebMaster {
	n := nexus.NewNexus(config.MTU)
	wm := &WebMaster{
		config:               config,
		devicesDiscovered:    make(map[string]db.DeviceInfo),
		staticFS:             staticFS,
		UnlockAttemptRecords: make(map[string]UnlockAttemptRecord),
		pin:                  config.PIN,
		trustedIPs:           append([]string(nil), config.TrustedIPs...),
		authService:          auth.NewService(config.JWTSecret),
		Nexus:                n,
		ShareManager:         NewShareManager(),
		MCPManager:           scrmcp.NewMCPServer(n),
	}
	secret := config.JWTSecret
	if secret == "" {
		secret = time.Now().String()
	}
	wm.jwtSecret = []byte(secret)
	return wm
}

func (wm *WebMaster) setRouter() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	r := gin.Default()
	if err := wm.configureTrustedProxies(r); err != nil {
		log.Fatalf("Failed to configure trusted proxies: %v", err)
	}

	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "pong over HTTPS"})
	})

	subFS, _ := fs.Sub(wm.staticFS, "static")
	r.StaticFS("/static", http.FS(subFS))

	r.GET("/site.webmanifest", func(ctx *gin.Context) {
		ctx.FileFromFS("static/favicon/site.webmanifest", http.FS(wm.staticFS))
	})
	r.GET("/favicon.ico", func(ctx *gin.Context) {
		// 注意：这里使用的是未经过 fs.Sub 裁剪的 wm.staticFS，所以路径包含 "static/"
		ctx.FileFromFS("static/favicon/favicon.ico", http.FS(wm.staticFS))
	})

	r.POST("/api/unlock", wm.handleUnlock)
	if !wm.config.DisableMCP && !consts.DEMO_MODE {
		log.Println("MCP available at /mcp")
		r.Any("/mcp", wm.mcpAuthMiddleware(), gin.WrapH(wm.MCPManager.HttpHandler))
	} else {
		log.Println("MCP is disabled")
	}

	r.GET("/", func(ctx *gin.Context) {
		ctx.Redirect(302, "/console")
	})
	r.GET("/version", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"version":    consts.VERSION,
			"commit":     consts.COMMIT,
			"build_time": consts.BUILD_TIME,
		})
	})

	r.GET("/login", wm.handleLoginUI)
	r.POST("/api/login", wm.handleLogin)
	r.POST("/api/passkey/login/begin", wm.handlePasskeyLoginBegin)
	r.POST("/api/passkey/login/finish", wm.handlePasskeyLoginFinish)
	r.GET("/setup", wm.handleSetupUI)
	r.POST("/api/setup", wm.handleSetup)

	r.GET("/shared/screen", func(ctx *gin.Context) {
		ctx.FileFromFS("shared.html", http.FS(wm.staticFS))
	})
	r.GET("/shared/screen/ws", wm.handleSharedScreenWS)

	consoleFS, err := fs.Sub(wm.staticFS, "console")
	if err != nil {
		log.Fatalf("Failed to mount console FS: %v", err)
	}
	consoleAssetsFS, _ := fs.Sub(consoleFS, "assets")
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

	// /unlock 改为返回 Svelte SPA（/login 与 /setup 的重定向逻辑保留在原 handler 内）
	r.GET("/unlock", wm.serveConsoleIndex)

	r.Use(wm.HybridAuthMiddleware())
	r.GET("/console", wm.serveConsoleIndex)
	r.GET("/console/*filepath", wm.serveConsoleIndex)

	screen := r.Group("/screen")
	{
		screen.GET("/:remoteuuid", func(ctx *gin.Context) {
			ctx.FileFromFS("screen.html", http.FS(wm.staticFS))
		})
		screen.GET("/ws", wm.handleScreenWS)
		screen.POST("/generate-share", MasterAdvancedMiddleware(wm.Nexus), wm.handleGenerateShare)
	}
	api := r.Group("/api")
	{
		api.GET("/console/bootstrap", wm.handleConsoleBootstrap)
		api.POST("/logout", wm.handleLogout)
		api.GET("/device/list", wm.handleListDevices)
		api.GET("/device/configDescription", wm.handleDeviceConfigDescription)
		api.GET("/device/streaming/status", wm.handleDeviceStreamingStatus)
		api.Any("/mcp", MasterAdvancedMiddleware(wm.Nexus), gin.WrapH(wm.MCPManager.HttpHandler))
		if consts.DEMO_MODE {
			wm.router = r
			return
		}
		api.GET("/auth/status", wm.handleAuthStatus)
		// PIN 登录只是局域网快捷解锁，不允许修改管理员账户
		account := api.Group("/account", wm.denyPINLogin())
		account.GET("", wm.handleAccount)
		account.POST("/password", wm.handleAccountPassword)
		account.POST("/password-enabled", wm.handlePasswordEnabled)
		account.POST("/passkey/begin", wm.handlePasskeyRegistrationBegin)
		account.POST("/passkey/finish", wm.handlePasskeyRegistrationFinish)
		account.POST("/passkey/delete", wm.handlePasskeyDelete)
		// PIN User storage is handled separately.
		api.Any("/account/storage", wm.handleAccountStorage)
		api.POST("/device/remove", wm.handleRemoveDevice)
		api.POST("/device/updateDisplayName", wm.handleUpdateDeviceDisplayName)
		api.POST("/vnc/create", wm.handleCreateVncDevice)
		api.GET("/gamestream/discover", wm.handleGameStreamDiscover)
		api.POST("/gamestream/pair", wm.handleGameStreamPair)
		api.POST("/android/discover", wm.handleAndroidDiscover)
		api.POST("/android/pair", wm.handleAndroidPair)
		api.POST("/android/qr", wm.handleAndroidQR)
		api.POST("/android/qr/pair", wm.handleAndroidQRPair)
		api.POST("/android/connect", wm.handleAndroidConnect)
		api.POST("/android/pushfile", MasterAdvancedMiddleware(wm.Nexus), wm.handleAndroidPushFile)
		api.GET("/android/shell", MasterAdvancedMiddleware(wm.Nexus), wm.ServeAndroidShellWS)
		api.GET("/android/listapps", MasterAdvancedMiddleware(wm.Nexus), wm.handleAndroidListApps)
		api.GET("/android/listfiles", MasterAdvancedMiddleware(wm.Nexus), wm.handleAndroidListFiles)
		api.GET("/android/downloadfile", MasterAdvancedMiddleware(wm.Nexus), wm.handleAndroidDownloadFile)
		// Builtin MCP, with JWT Auth, rather than MCP secret

	}

	wm.router = r
}

func (wm *WebMaster) Serve(listen string, tls_on bool, tls_hostname string) {
	wm.setRouter()
	if tls_on {
		cert, err := loadOrGenerateCert(tls_hostname)
		if err != nil {
			log.Fatalf("Failed to generate or load TLS certificate: %v", err)
		}
		srv := &http.Server{
			Addr:    listen,
			Handler: wm.router,
			TLSConfig: &tls.Config{
				Certificates: []tls.Certificate{cert},
			},
		}
		err = srv.ListenAndServeTLS("", "")
		if err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
		return
	} else {
		log.Printf("Starting server without TLS on %s", listen)
		err := http.ListenAndServe(listen, wm.router)
		if err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
	}
}

func (wm *WebMaster) Close() {
	nexus := wm.Nexus
	if nexus != nil {
		_ = nexus.Close()
		wm.Nexus = nil
	}
}
