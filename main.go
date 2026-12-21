package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"scrmux/auth"
	"scrmux/config"
	"scrmux/consts"
	db "scrmux/database"
	"scrmux/webservice"
	"strconv"
	"strings"
	"syscall"

	"github.com/gin-gonic/gin"
	"golang.org/x/term"
)

//go:embed public
var publicFS embed.FS

var (
	Version   = "dev"
	Commit    = "none"
	BuildTime = "unknown"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-v" || os.Args[1] == "--version") {
		fmt.Printf("scrmux %s (commit: %s, built at: %s)\n", Version, Commit, BuildTime)
		return
	}
	consts.VERSION = Version
	consts.COMMIT = Commit
	consts.BUILD_TIME = BuildTime
	gin.SetMode(gin.ReleaseMode)

	var DATA_DIR string
	var TLS bool
	var DOMAIN string
	var LISTEN string
	var resetUsername string
	var demo bool

	flag.StringVar(&DATA_DIR, "D", getEnvNonEmptyString("DATA_DIR", "./data"), "directory to store data")
	envTLS, envTLSSet := mustGetEnvBool("TLS")
	flag.BoolVar(&TLS, "tls", envTLS, "enable TLS")
	flag.StringVar(&DOMAIN, "domain", getEnvString("DOMAIN", ""), "Domain name for the server")
	flag.StringVar(&LISTEN, "listen", getEnvString("LISTEN", ""), "IP address to bind the server to")
	flag.StringVar(&resetUsername, "reset-password", "", "reset a user's password and exit")
	envDemo, _ := mustGetEnvBool("DEMO")
	flag.BoolVar(&demo, "demo", envDemo, "enable demo mode")
	flag.Parse()

	if strings.TrimSpace(DATA_DIR) == "" {
		log.Fatalf("Data directory (-D / DATA_DIR) must not be empty")
	}

	if demo {
		consts.DEMO_MODE = true
		log.Println("Running in demo mode")
	}

	resetRequested := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "reset-password" {
			resetRequested = true
		}
	})
	if resetRequested {
		if err := resetPassword(DATA_DIR, resetUsername, os.Stdout); err != nil {
			log.Fatalf("Password reset failed: %v", err)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pub, err := fs.Sub(publicFS, "public")
	if err != nil {
		log.Fatalf("Failed to load embedded public assets: %v", err)
	}
	// 若部署环境需跨 UID 访问数据目录，可按需改为 0750 或 0755
	if err := os.MkdirAll(DATA_DIR, 0700); err != nil {
		log.Fatalf("create data dir failed: %v", err)
	}
	consts.DATA_DIR = DATA_DIR

	cfgStore, err := config.Load(filepath.Join(DATA_DIR, "config.yml"))
	if err != nil {
		log.Fatalf("Failed to load config.yml: %v", err)
	}
	cfg := cfgStore.Get()

	jwtSecret := strings.TrimSpace(cfg.JWTSecret)
	if jwtSecret == "" || jwtSecret == "change_before_use" {
		fatalWithPause("JWT secret is not set or is the default value! Please set a proper JWT secret in the config.yml")
	}
	if len(jwtSecret) < 32 {
		log.Println("Warning: jwt_secret is shorter than 32 characters; consider generating a stronger random secret")
	}

	if !demo && !cfg.DisableMCP {
		mcpSecret := strings.TrimSpace(cfg.MCPSecret)
		if mcpSecret == "" || mcpSecret == "change_before_use" {
			fatalWithPause("MCP secret is not set or is the default value! Please set a proper MCP secret in the config.yml")
		}
		if len(mcpSecret) < 32 {
			log.Println("Warning: mcp_secret is shorter than 32 characters; consider generating a stronger random secret")
		}
	}

	checkCfg := cfg
	if demo {
		checkCfg.DisableMCP = true
	}
	if err := checkCfg.ValidateRuntime(); err != nil {
		fatalWithPause(fmt.Sprintf("Invalid config.yml: %v", err))
	}

	listen, domain, tlsOn := cfg.Listen, cfg.Domain, cfg.TLS
	if v := strings.TrimSpace(LISTEN); v != "" {
		listen = v
	}
	if v := strings.TrimSpace(DOMAIN); v != "" {
		domain = v
	}
	// 判断命令行或环境变量是否显式指定了 TLS
	tlsExplicitlySet := envTLSSet
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "tls" {
			tlsExplicitlySet = true
		}
	})
	if tlsExplicitlySet {
		tlsOn = TLS
	}

	dbPath := filepath.Join(DATA_DIR, "scrmux.db")
	log.Printf("Loading database from: %s", dbPath)
	myDB, err := db.InitDB(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	consts.DB = myDB

	webMaster := webservice.New(cfgStore, pub)
	log.Printf("Data directory: %s", DATA_DIR)
	log.Printf("Listening on %s", listen)
	log.Printf("TLS enabled: %v", tlsOn)
	log.Printf("Trusted IPs: %v", cfg.TrustedIPs)
	go webMaster.Serve(listen, tlsOn, domain)

	<-ctx.Done()
	stop() // 恢复默认信号处理，便于二次 Ctrl+C 强制退出
	log.Println("Closing...")
	webMaster.Close()
	_ = consts.DB.Close()
}

func resetPassword(dataDir, username string, output io.Writer) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("username must not be empty")
	}
	dbPath := filepath.Join(dataDir, "scrmux.db")
	info, err := os.Lstat(dbPath)
	if err != nil {
		return fmt.Errorf("access database: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("database path is not a regular file")
	}
	database, err := db.InitDB(dbPath)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	defer database.Close()

	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return fmt.Errorf("generate password: %w", err)
	}
	password := base64.RawURLEncoding.EncodeToString(random)
	if err := auth.ResetPassword(database, username, password); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(output, "New password for %q: %s\n", username, password); err != nil {
		return fmt.Errorf("write new password: %w", err)
	}
	return nil
}

func mustGetEnvBool(key string) (val bool, ok bool) {
	if raw, exists := os.LookupEnv(key); exists && strings.TrimSpace(raw) != "" {
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			log.Fatalf("Invalid boolean value for %s=%q: %v", key, raw, err)
		}
		return parsed, true
	}
	return false, false
}

func getEnvString(key string, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}

func getEnvNonEmptyString(key string, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func fatalWithPause(message string) {
	log.Println(consts.ColorRed + message + consts.ColorReset)
	waitAnyKey()
	os.Exit(1)
}

func waitAnyKey() {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return // 非交互式终端（如重定向、后台服务）直接跳过
	}
	fmt.Print("Press any key to continue...\r\n")
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return
	}
	defer term.Restore(fd, oldState)

	var buf [1]byte
	_, _ = os.Stdin.Read(buf[:])
	fmt.Println()
}
