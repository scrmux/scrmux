package webservice

import (
	"io/fs"
	"net/http"
	"scrmux/consts"

	"github.com/gin-gonic/gin"
)

// /api/console/bootstrap
func (wm *WebMaster) handleConsoleBootstrap(c *gin.Context) {
	loginMethod, _ := c.Get("login_method")
	if loginMethod == nil {
		loginMethod = ""
	}

	c.JSON(http.StatusOK, gin.H{
		"version":      consts.VERSION,
		"commit":       consts.COMMIT,
		"build_time":   consts.BUILD_TIME,
		"is_demo":      consts.DEMO_MODE,
		"login_method": loginMethod,
		"mcp_enabled":  !wm.configStore.Get().DisableMCP && !consts.DEMO_MODE,
	})
}

func (wm *WebMaster) handleLogout(c *gin.Context) {
	c.SetCookie("auth_token", "", -1, "/", "", wm.configStore.Get().TLS, true)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (wm *WebMaster) serveConsoleIndex(c *gin.Context) {
	html, err := fs.ReadFile(wm.staticFS, "console/index.html")
	if err != nil {
		c.String(http.StatusServiceUnavailable, "Console frontend not built. Run `make build-web`.")
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", html)
}
