// account.go
package webservice

import (
	"encoding/base64"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"scrmux/auth"
	"scrmux/consts"

	"github.com/gin-gonic/gin"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"golang.org/x/crypto/bcrypt"
)

type accountUser struct {
	id          int
	name        string
	handle      []byte
	credentials []webauthn.Credential
}

func (u *accountUser) WebAuthnID() []byte                         { return u.handle }
func (u *accountUser) WebAuthnName() string                       { return u.name }
func (u *accountUser) WebAuthnDisplayName() string                { return u.name }
func (u *accountUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

type ceremony struct {
	Session      webauthn.SessionData `json:"session"`
	Name         string               `json:"name,omitempty"`
	Discoverable bool                 `json:"discoverable,omitempty"`
}

var errInvalidCeremony = errors.New("invalid or expired WebAuthn session")

func sameOrigin(c *gin.Context) (*url.URL, error) {
	origin, err := url.Parse(c.GetHeader("Origin"))
	if err != nil || origin == nil || (origin.Scheme != "https" && origin.Scheme != "http") ||
		origin.Host == "" || !strings.EqualFold(origin.Host, c.Request.Host) ||
		origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return nil, errors.New("invalid request origin")
	}
	return origin, nil
}

func passkeyRP(c *gin.Context) (*webauthn.WebAuthn, string, error) {
	origin, err := sameOrigin(c)
	if err != nil {
		return nil, "", err
	}
	host := strings.ToLower(origin.Hostname())
	if origin.Scheme != "https" || net.ParseIP(host) != nil || host == "localhost" || !strings.Contains(host, ".") {
		return nil, "", errors.New("passkeys require HTTPS and a domain name")
	}
	w, err := webauthn.New(&webauthn.Config{
		RPID:          host,
		RPDisplayName: "scrmux",
		RPOrigins:     []string{origin.String()},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
	})
	return w, origin.String(), err
}

func accountError(c *gin.Context, err error) {
	log.Printf("account operation failed: %v", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "Account operation failed"})
}

func requireSameOrigin(c *gin.Context) bool {
	if _, err := sameOrigin(c); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "Invalid request origin"})
		return false
	}
	return true
}

func (wm *WebMaster) denyPINLogin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("login_method") == "pin" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Account settings are unavailable with PIN login"})
			return
		}
		c.Next()
	}
}

func (wm *WebMaster) handleAccount(c *gin.Context) {
	u, err := accountUserByName("")
	if err != nil {
		accountError(c, err)
		return
	}
	var enabled bool
	if err := consts.DB.QueryRow("SELECT password_enabled FROM user_security WHERE user_id = ?", u.id).Scan(&enabled); err != nil {
		accountError(c, err)
		return
	}
	rows, err := consts.DB.Query("SELECT id, name, rp_id, created_at FROM passkeys WHERE user_id = ? ORDER BY created_at, rowid", u.id)
	if err != nil {
		accountError(c, err)
		return
	}
	defer rows.Close()
	keys := make([]gin.H, 0)
	for rows.Next() {
		var id []byte
		var name, rpID string
		var created time.Time
		if err := rows.Scan(&id, &name, &rpID, &created); err != nil {
			accountError(c, err)
			return
		}
		keys = append(keys, gin.H{"id": base64.RawURLEncoding.EncodeToString(id), "name": name, "rp_id": rpID, "created_at": created})
	}
	if err := rows.Err(); err != nil {
		accountError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"username": u.name, "password_enabled": enabled, "passkeys": keys})
}

func (wm *WebMaster) handleAccountPassword(c *gin.Context) {
	if !requireSameOrigin(c) {
		return
	}
	var req struct {
		Password        string `json:"password"`
		CurrentPassword string `json:"current_password"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.Password) < 8 || len(req.Password) > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Password must be 8–72 bytes"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		accountError(c, err)
		return
	}
	wm.authMu.Lock()
	defer wm.authMu.Unlock()
	u, err := accountUserByName("")
	if err == nil {
		var current string
		err = consts.DB.QueryRow("SELECT password_hash FROM users WHERE id = ?", u.id).Scan(&current)
		if err == nil && bcrypt.CompareHashAndPassword([]byte(current), []byte(req.CurrentPassword)) != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "Current password is incorrect"})
			return
		}
	}
	if err == nil {
		_, err = consts.DB.Exec("UPDATE users SET password_hash = ? WHERE id = ?", string(hash), u.id)
	}
	if err != nil {
		accountError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Password updated"})
}

func (wm *WebMaster) handlePasswordEnabled(c *gin.Context) {
	if !requireSameOrigin(c) {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	wm.authMu.Lock()
	defer wm.authMu.Unlock()
	u, err := accountUserByName("")
	if err != nil {
		accountError(c, err)
		return
	}
	if !*req.Enabled {
		w, _, rpErr := passkeyRP(c)
		if rpErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Disable password login from an HTTPS domain with a registered passkey"})
			return
		}
		var count int
		err = consts.DB.QueryRow("SELECT count(*) FROM passkeys WHERE user_id = ? AND rp_id = ?", u.id, w.Config.RPID).Scan(&count)
		if err != nil {
			accountError(c, err)
			return
		}
		if count == 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "Register a passkey for this domain before disabling password login"})
			return
		}
	}
	if _, err := consts.DB.Exec("UPDATE user_security SET password_enabled = ? WHERE user_id = ?", *req.Enabled, u.id); err != nil {
		accountError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Password login updated"})
}

func (wm *WebMaster) handleLogin(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Please enter the username"})
		return
	}
	if req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Please enter the password"})
		return
	}

	wm.authMu.Lock()
	token, err := wm.authService.Login(req.Username, req.Password)
	wm.authMu.Unlock()
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid username or password"})
		} else {
			accountError(c, err)
		}
		return
	}

	c.SetCookie("auth_token", token, 7*24*60*60, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{
		"message": "Success",
		"token":   token,
	})
}
