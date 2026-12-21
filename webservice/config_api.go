// webservice/config_api.go
package webservice

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"scrmux/config"

	"github.com/gin-gonic/gin"
)

type configValidationError struct {
	err error
}

func (e configValidationError) Error() string { return e.err.Error() }
func (e configValidationError) Unwrap() error { return e.err }

type configBootstrapView struct {
	Listen         string   `json:"listen"`
	TLS            bool     `json:"tls"`
	Domain         string   `json:"domain"`
	TrustedProxies []string `json:"trusted_proxies"`
}

type configResponse struct {
	Bootstrap     configBootstrapView `json:"bootstrap"`
	MCPSecret     string              `json:"mcp_secret"`
	DisableMCP    bool                `json:"disable_mcp"`
	TrustedIPs    []string            `json:"trusted_ips"`
	HasPIN        bool                `json:"has_pin"`
	MTU           uint16              `json:"mtu"`
	UDPRangeStart uint16              `json:"udp_range_start"`
	UDPRangeEnd   uint16              `json:"udp_range_end"`
	ICEServers    []string            `json:"ice_servers"`
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func normalizeStringList(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		val := strings.TrimSpace(raw)
		if val == "" {
			continue
		}
		if _, dup := seen[val]; dup {
			continue
		}
		seen[val] = struct{}{}
		out = append(out, val)
	}
	return out
}

func toConfigResponse(cfg config.Config) configResponse {
	return configResponse{
		Bootstrap: configBootstrapView{
			Listen:         cfg.Listen,
			TLS:            cfg.TLS,
			Domain:         cfg.Domain,
			TrustedProxies: nonNilSlice(cfg.TrustedProxies),
		},
		MCPSecret:     cfg.MCPSecret,
		DisableMCP:    cfg.DisableMCP,
		TrustedIPs:    nonNilSlice(cfg.TrustedIPs),
		HasPIN:        cfg.PIN != "",
		MTU:           cfg.MTU,
		UDPRangeStart: cfg.UDPRangeStart,
		UDPRangeEnd:   cfg.UDPRangeEnd,
		ICEServers:    nonNilSlice(cfg.ICEServers),
	}
}

func (wm *WebMaster) handleGetConfig(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, toConfigResponse(wm.configStore.Get()))
}

func (wm *WebMaster) handleUpdateConfig(c *gin.Context) {
	if !requireSameOrigin(c) {
		return
	}

	var req struct {
		MCPSecret     *string   `json:"mcp_secret"`
		DisableMCP    *bool     `json:"disable_mcp"`
		TrustedIPs    *[]string `json:"trusted_ips"`
		PIN           *string   `json:"pin"`
		MTU           *uint16   `json:"mtu"`
		UDPRangeStart *uint16   `json:"udp_range_start"`
		UDPRangeEnd   *uint16   `json:"udp_range_end"`
		ICEServers    *[]string `json:"ice_servers"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
		return
	}

	updated, err := wm.configStore.Update(func(cfg *config.Config) error {
		if req.MCPSecret != nil {
			cfg.MCPSecret = strings.TrimSpace(*req.MCPSecret)
		}
		if req.DisableMCP != nil {
			cfg.DisableMCP = *req.DisableMCP
		}
		if req.TrustedIPs != nil {
			cfg.TrustedIPs = normalizeStringList(*req.TrustedIPs)
		}
		if req.PIN != nil {
			cfg.PIN = strings.TrimSpace(*req.PIN)
		}
		if req.MTU != nil {
			cfg.MTU = *req.MTU
		}
		if req.UDPRangeStart != nil {
			cfg.UDPRangeStart = *req.UDPRangeStart
		}
		if req.UDPRangeEnd != nil {
			cfg.UDPRangeEnd = *req.UDPRangeEnd
		}
		if req.ICEServers != nil {
			cfg.ICEServers = normalizeStringList(*req.ICEServers)
		}

		if err := cfg.ValidateRuntime(); err != nil {
			return configValidationError{err: err}
		}
		return nil
	})
	if err != nil {
		var valErr configValidationError
		if errors.As(err, &valErr) {
			c.JSON(http.StatusBadRequest, gin.H{"error": valErr.Error()})
			return
		}
		log.Printf("[config] failed to update config.yml: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save configuration"})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, toConfigResponse(updated))
}

func (wm *WebMaster) handleRotateMCPSecret(c *gin.Context) {
	if !requireSameOrigin(c) {
		return
	}

	newSecret, err := config.GenerateSecret()
	if err != nil {
		log.Printf("[config] failed to generate MCP secret: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate MCP secret"})
		return
	}

	updated, err := wm.configStore.Update(func(cfg *config.Config) error {
		cfg.MCPSecret = newSecret
		if err := cfg.ValidateRuntime(); err != nil {
			return configValidationError{err: err}
		}
		return nil
	})
	if err != nil {
		log.Printf("[config] failed to persist rotated MCP secret: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save configuration"})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, toConfigResponse(updated))
}
