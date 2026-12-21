package webservice

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"scrmux/consts"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

func (wm *WebMaster) handlePasskeyDelete(c *gin.Context) {
	if !requireSameOrigin(c) {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if c.ShouldBindJSON(&req) != nil || req.ID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	id, err := base64.RawURLEncoding.DecodeString(req.ID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid passkey ID"})
		return
	}
	wm.authMu.Lock()
	defer wm.authMu.Unlock()
	u, err := accountUserByName("")
	if err != nil {
		accountError(c, err)
		return
	}
	var enabled bool
	var count int
	err = consts.DB.QueryRow(`SELECT password_enabled, (SELECT count(*) FROM passkeys WHERE user_id = ?) FROM user_security WHERE user_id = ?`, u.id, u.id).Scan(&enabled, &count)
	if err != nil {
		accountError(c, err)
		return
	}
	if !enabled && count <= 1 {
		c.JSON(http.StatusConflict, gin.H{"error": "Enable password login before deleting the last passkey"})
		return
	}
	result, err := consts.DB.Exec("DELETE FROM passkeys WHERE id = ? AND user_id = ?", id, u.id)
	if err != nil {
		accountError(c, err)
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		accountError(c, err)
		return
	}
	if n == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Passkey not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Passkey deleted"})
}

func saveCeremony(c *gin.Context, userID int, kind, origin string, data ceremony) error {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return err
	}
	id := base64.RawURLEncoding.EncodeToString(value)
	encoded, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := consts.DB.Exec("DELETE FROM webauthn_sessions WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return err
	}
	result, err := consts.DB.Exec(`INSERT INTO webauthn_sessions
		SELECT ?, ?, ?, ?, ?, ? WHERE (SELECT count(*) FROM webauthn_sessions) < 1000`,
		id, userID, kind, origin, encoded, time.Now().Add(5*time.Minute).Unix())
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("too many pending WebAuthn sessions")
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: "webauthn_session", Value: id, Path: "/api/", MaxAge: 300, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	return nil
}

func takeCeremony(c *gin.Context, kind, origin string) (int, ceremony, error) {
	var userID int
	var data ceremony
	id, err := c.Cookie("webauthn_session")
	if err != nil {
		return 0, data, err
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: "webauthn_session", Value: "", Path: "/api/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	var encoded []byte
	err = consts.DB.QueryRow("DELETE FROM webauthn_sessions WHERE id = ? AND kind = ? AND origin = ? AND expires_at > ? RETURNING user_id, data", id, kind, origin, time.Now().Unix()).Scan(&userID, &encoded)
	if err != nil {
		return 0, data, err
	}
	err = json.Unmarshal(encoded, &data)
	return userID, data, err
}

func ceremonyUser(c *gin.Context, kind, origin string) (*accountUser, ceremony, error) {
	userID, session, err := takeCeremony(c, kind, origin)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, http.ErrNoCookie) {
		return nil, session, errInvalidCeremony
	}
	if err != nil {
		return nil, session, err
	}
	u, err := accountUserByName("")
	if err != nil {
		return nil, session, err
	}
	if u.id != userID {
		return nil, session, errInvalidCeremony
	}
	return u, session, nil
}

func (wm *WebMaster) handlePasskeyRegistrationBegin(c *gin.Context) {
	w, origin, err := passkeyRP(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" || len(req.Name) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a passkey name (up to 100 bytes)"})
		return
	}
	u, err := accountUserByName("")
	if err != nil {
		accountError(c, err)
		return
	}
	exclusions := make([]protocol.CredentialDescriptor, 0, len(u.credentials))
	for _, cred := range u.credentials {
		exclusions = append(exclusions, cred.Descriptor())
	}
	options, session, err := w.BeginRegistration(u, webauthn.WithExclusions(exclusions))
	if err == nil {
		err = saveCeremony(c, u.id, "registration", origin, ceremony{Session: *session, Name: strings.TrimSpace(req.Name)})
	}
	if err != nil {
		accountError(c, err)
		return
	}
	c.JSON(http.StatusOK, options)
}

func (wm *WebMaster) handlePasskeyRegistrationFinish(c *gin.Context) {
	w, origin, err := passkeyRP(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	wm.authMu.Lock()
	defer wm.authMu.Unlock()
	u, session, err := ceremonyUser(c, "registration", origin)
	if err != nil {
		if errors.Is(err, errInvalidCeremony) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Registration session expired"})
		} else {
			accountError(c, err)
		}
		return
	}
	credential, err := w.FinishRegistration(u, session.Session, c.Request)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Passkey registration failed"})
		return
	}
	encoded, err := json.Marshal(credential)
	if err == nil {
		_, err = consts.DB.Exec("INSERT INTO passkeys (id, user_id, rp_id, name, credential) VALUES (?, ?, ?, ?, ?)", credential.ID, u.id, w.Config.RPID, session.Name, encoded)
	}
	if err != nil {
		accountError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Passkey registered"})
}

func (wm *WebMaster) handlePasskeyLoginBegin(c *gin.Context) {
	w, origin, err := passkeyRP(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var req struct {
		Username string `json:"username"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	username := strings.TrimSpace(req.Username)
	if username == "" {
		// webauthn_sessions.user_id 为 NOT NULL 且外键指向 users(id)，
		// 这里仅借用 adminUserID() 满足约束；下发的 options 不含用户或凭据信息，
		// finish 阶段也不读取该 user_id。
		userID, err := adminUserID()
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Passkey login unavailable"})
			} else {
				accountError(c, err)
			}
			return
		}
		options, session, err := w.BeginDiscoverableLogin(
			webauthn.WithUserVerification(protocol.VerificationRequired),
		)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Passkey login unavailable"})
			return
		}
		if err := saveCeremony(c, userID, "login", origin, ceremony{
			Session:      *session,
			Discoverable: true,
		}); err != nil {
			accountError(c, err)
			return
		}
		c.JSON(http.StatusOK, options)
		return
	}

	// 兼容旧的非可发现凭据：前端显式传了用户名时按指定用户发起登录
	u, err := accountUserByName(username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Passkey login unavailable"})
		} else {
			accountError(c, err)
		}
		return
	}
	options, session, err := w.BeginLogin(u)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Passkey login unavailable"})
		return
	}
	if err := saveCeremony(c, u.id, "login", origin, ceremony{Session: *session}); err != nil {
		accountError(c, err)
		return
	}
	c.JSON(http.StatusOK, options)
}

func (wm *WebMaster) handlePasskeyLoginFinish(c *gin.Context) {
	w, origin, err := passkeyRP(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	wm.authMu.Lock()
	defer wm.authMu.Unlock()

	userID, session, err := takeCeremony(c, "login", origin)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, http.ErrNoCookie) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Login session expired"})
		return
	}
	if err != nil {
		accountError(c, err)
		return
	}

	var (
		u          *accountUser
		credential *webauthn.Credential
	)

	if session.Discoverable {
		var wu webauthn.User
		wu, credential, err = w.FinishPasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
			return accountUserByHandle(rawID, userHandle, w.Config.RPID)
		}, session.Session, c.Request)
		if err == nil {
			var ok bool
			u, ok = wu.(*accountUser)
			if !ok {
				u = nil
			}
		}
	} else {
		u, err = accountUserByName("")
		if err != nil {
			accountError(c, err)
			return
		}
		if u.id != userID {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Login session expired"})
			return
		}
		credential, err = w.FinishLogin(u, session.Session, c.Request)
	}

	if err != nil || u == nil || credential == nil || credential.Authenticator.CloneWarning {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Passkey verification failed"})
		return
	}

	encoded, err := json.Marshal(credential)
	if err == nil {
		var result sql.Result
		result, err = consts.DB.Exec(
			"UPDATE passkeys SET credential = ? WHERE id = ? AND user_id = ? AND rp_id = ?",
			encoded, credential.ID, u.id, w.Config.RPID,
		)
		if err == nil {
			var n int64
			n, err = result.RowsAffected()
			if err == nil && n != 1 {
				err = fmt.Errorf("passkey no longer exists for this domain")
			}
		}
	}
	if err != nil {
		accountError(c, err)
		return
	}

	token, err := wm.authService.LoginWithPasskey(u.id, u.name)
	if err != nil {
		accountError(c, err)
		return
	}
	c.SetCookie("auth_token", token, 7*24*60*60, "/", "", true, true)
	c.JSON(http.StatusOK, gin.H{"message": "Success", "token": token})
}
