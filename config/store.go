// config/store.go
package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/goccy/go-yaml"
)

type Config struct {
	// Bootstrap（启动期生效，前端仅展示，修改需重启）
	Listen         string   `yaml:"listen"`
	TLS            bool     `yaml:"tls"`
	Domain         string   `yaml:"domain"`
	TrustedProxies []string `yaml:"trusted_proxies"`
	JWTSecret      string   `yaml:"jwt_secret"`

	// Runtime（支持前端修改与原子落盘）
	MCPSecret     string   `yaml:"mcp_secret"`
	DisableMCP    bool     `yaml:"disable_mcp"`
	TrustedIPs    []string `yaml:"trusted_ips"`
	PIN           string   `yaml:"pin"`
	MTU           uint16   `yaml:"mtu"`
	UDPRangeStart uint16   `yaml:"udp_range_start"`
	UDPRangeEnd   uint16   `yaml:"udp_range_end"`
	ICEServers    []string `yaml:"ice_servers"`
}

func (c Config) Clone() Config {
	c.TrustedProxies = slices.Clone(c.TrustedProxies)
	c.TrustedIPs = slices.Clone(c.TrustedIPs)
	c.ICEServers = slices.Clone(c.ICEServers)
	return c
}

func GenerateSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

func Default() Config {
	return Config{
		Domain:         "localhost",
		Listen:         "127.0.0.1:8081",
		TLS:            false,
		TrustedProxies: []string{},
		TrustedIPs:     []string{"127.0.0.1", "::1"},
		MTU:            1200,
		UDPRangeStart:  51200,
		UDPRangeEnd:    51210,
		ICEServers:     []string{"stun:stun.l.google.com:19302"},
	}
}

func (c Config) ValidateRuntime() error {
	if c.PIN != "" && (len(c.PIN) != 6 || strings.Trim(c.PIN, "0123456789") != "") {
		return fmt.Errorf("pin must be empty or exactly 6 digits")
	}
	for _, raw := range c.TrustedIPs {
		entry := strings.TrimSpace(raw)
		if _, err := netip.ParseAddr(entry); err != nil {
			if _, err2 := netip.ParsePrefix(entry); err2 != nil {
				return fmt.Errorf("invalid trusted_ip %q", raw)
			}
		}
	}
	if !c.DisableMCP && (strings.TrimSpace(c.MCPSecret) == "" || c.MCPSecret == "change_before_use") {
		return fmt.Errorf("mcp_secret must be set when MCP is enabled")
	}
	if c.MTU < 576 || c.MTU > 1500 {
		return fmt.Errorf("mtu must be between 576 and 1500")
	}
	if c.UDPRangeStart != 0 || c.UDPRangeEnd != 0 {
		if c.UDPRangeStart < 1024 || c.UDPRangeStart > c.UDPRangeEnd {
			return fmt.Errorf("udp port range must be 1024..65535 with start <= end (or both 0)")
		}
	}
	for _, raw := range c.ICEServers {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || !slices.Contains([]string{"stun", "stuns", "turn", "turns"}, strings.ToLower(u.Scheme)) || (u.Host == "" && u.Opaque == "") {
			return fmt.Errorf("invalid ice_server %q", raw)
		}
	}
	return nil
}

type Store struct {
	path string
	mu   sync.RWMutex
	data Config
}

func Load(path string) (*Store, error) {
	cfg := Default()

	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		jwtSecret, err := GenerateSecret()
		if err != nil {
			return nil, err
		}
		mcpSecret, err := GenerateSecret()
		if err != nil {
			return nil, err
		}
		cfg.JWTSecret = jwtSecret
		cfg.MCPSecret = mcpSecret
		if err := writeAtomic(path, cfg); err != nil {
			return nil, err
		}
		log.Printf("Created default config with generated JWT and MCP secrets at %s", path)
		return &Store{path: path, data: cfg}, nil
	}

	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}

	// 兼容旧字段 ip_listen / port_listen
	var dep struct {
		ListenIP   string `yaml:"ip_listen"`
		ListenPort int    `yaml:"port_listen"`
	}
	if yaml.Unmarshal(raw, &dep) == nil && (dep.ListenIP != "" || dep.ListenPort != 0) {
		cfg.Listen = net.JoinHostPort(dep.ListenIP, strconv.Itoa(dep.ListenPort))
		log.Printf("Migrated deprecated ip_listen/port_listen to listen=%s", cfg.Listen)
		if err := writeAtomic(path, cfg); err != nil {
			log.Printf("Failed to save migrated config: %v", err)
		}
	}

	log.Printf("Loaded user config from %s", path)
	return &Store{path: path, data: cfg}, nil
}

func (s *Store) Dummy(cfg Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = cfg
}

// Get 返回深拷贝快照，避免并发读写切片竞争
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Clone()
}

// Update 在校验和原子写盘成功后才切换内存快照
func (s *Store) Update(mutate func(c *Config) error) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.data.Clone()
	if err := mutate(&next); err != nil {
		return s.data.Clone(), err
	}
	if err := next.ValidateRuntime(); err != nil {
		return s.data.Clone(), err
	}
	if err := writeAtomic(s.path, next); err != nil {
		return s.data.Clone(), err
	}
	s.data = next
	return next.Clone(), nil
}

func writeAtomic(path string, cfg Config) error {
	bytes, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".config-*.yml.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(bytes); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
