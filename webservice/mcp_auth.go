package webservice

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"scrmux/consts"
	"strings"

	"github.com/gin-gonic/gin"
)

func (wm *WebMaster) mcpAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := wm.configStore.Get()
		if cfg.DisableMCP || consts.DEMO_MODE {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "MCP is unavailable"})
			return
		}
		if cfg.MCPSecret == "" {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "MCP is unavailable: mcp_secret is not configured"})
			return
		}

		headers := c.Request.Header.Values("Authorization")
		if len(headers) == 1 {
			fields := strings.Fields(headers[0])
			if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
				expected := sha256.Sum256([]byte(cfg.MCPSecret))
				provided := sha256.Sum256([]byte(fields[1]))
				if subtle.ConstantTimeCompare(provided[:], expected[:]) == 1 {
					c.Next()
					return
				}
			}
		}

		c.Header("WWW-Authenticate", `Bearer realm="mcp"`)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	}
}
