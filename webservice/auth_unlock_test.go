package webservice

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"scrmux/config"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestUnlockRouter(t *testing.T, proxies, trustedIPs []string) (*WebMaster, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	wm := &WebMaster{
		UnlockAttemptRecords: make(map[string]UnlockAttemptRecord),
		jwtSecret:            []byte("test-secret-0123456789"),
		configStore:          &config.Store{},
	}
	wm.configStore.Dummy(config.Config{
		PIN:            "482916",
		TrustedProxies: proxies,
	})

	r := gin.New()
	if err := wm.configureTrustedProxies(r); err != nil {
		t.Fatalf("configureTrustedProxies failed: %v", err)
	}
	r.POST("/api/unlock", wm.handleUnlock)
	return wm, r
}

func postUnlock(r *gin.Engine, remoteAddr, pin string, headers http.Header) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"pin": pin})
	req := httptest.NewRequest(http.MethodPost, "/api/unlock", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	req.RemoteAddr = remoteAddr

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestHandleUnlockProxyBypassRegression(t *testing.T) {
	trustedIPs := []string{"127.0.0.1", "::1", "192.168.0.0/24"}

	tests := []struct {
		name       string
		proxies    []string
		remoteAddr string
		headers    http.Header
		wantStatus int
	}{
		{
			name:       "direct spoofed X-Forwarded-For",
			remoteAddr: "203.0.113.9:50000",
			headers:    http.Header{"X-Forwarded-For": {"127.0.0.1"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "direct spoofed X-Real-IP",
			remoteAddr: "203.0.113.9:50000",
			headers:    http.Header{"X-Real-IP": {"127.0.0.1"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "unconfigured local proxy forwards external client",
			remoteAddr: "127.0.0.1:50000",
			headers:    http.Header{"X-Forwarded-For": {"203.0.113.9"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "trusted proxy with spoofed left-most XFF",
			proxies:    []string{"127.0.0.1"},
			remoteAddr: "127.0.0.1:50000",
			headers:    http.Header{"X-Forwarded-For": {"127.0.0.1, 203.0.113.9"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "trusted proxy with multiple XFF header lines",
			proxies:    []string{"127.0.0.1"},
			remoteAddr: "127.0.0.1:50000",
			headers:    http.Header{"X-Forwarded-For": {"127.0.0.1", "203.0.113.9"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "trusted proxy missing XFF fails closed",
			proxies:    []string{"127.0.0.1"},
			remoteAddr: "127.0.0.1:50000",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "trusted proxy malformed XFF fails closed",
			proxies:    []string{"127.0.0.1"},
			remoteAddr: "127.0.0.1:50000",
			headers:    http.Header{"X-Forwarded-For": {"[203.0.113.9]:1234"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "trusted proxy XFF contains only proxy IP fails closed",
			proxies:    []string{"127.0.0.1"},
			remoteAddr: "127.0.0.1:50000",
			headers:    http.Header{"X-Forwarded-For": {"127.0.0.1"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "direct trusted IP reaches PIN check",
			remoteAddr: "127.0.0.1:50000",
			wantStatus: http.StatusOK,
		},
		{
			name:       "trusted proxy forwards trusted LAN IP",
			proxies:    []string{"127.0.0.1"},
			remoteAddr: "127.0.0.1:50000",
			headers:    http.Header{"X-Forwarded-For": {"192.168.0.10"}},
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, r := newTestUnlockRouter(t, tc.proxies, trustedIPs)
			w := postUnlock(r, tc.remoteAddr, "000000", tc.headers)
			if w.Code != tc.wantStatus {
				t.Fatalf("got status %d, want %d; body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
		})
	}
}

func TestConfigureTrustedProxiesRejectsWildcard(t *testing.T) {
	invalid := []string{"0.0.0.0/0", "::/0", "0.0.0.0", "::", "::ffff:127.0.0.0/104", "not-an-ip"}
	for _, entry := range invalid {
		t.Run(entry, func(t *testing.T) {
			wm := &WebMaster{
				configStore: &config.Store{},
			}
			wm.configStore.Dummy(config.Config{TrustedProxies: []string{entry}})
			r := gin.New()
			if err := wm.configureTrustedProxies(r); err == nil {
				t.Fatalf("expected error for %q, got nil", entry)
			}
		})
	}
}

func TestHandleUnlockGlobalCooldown(t *testing.T) {
	_, r := newTestUnlockRouter(t, nil, []string{"192.168.0.0/24"})

	for i := 1; i <= 19; i++ {
		w := postUnlock(r, fmt.Sprintf("192.168.0.%d:50000", i), "000000", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("attempt %d: got %d, want 200; body=%s", i, w.Code, w.Body.String())
		}
	}

	// 第 20 次跨 IP 失败触发全局冷却
	w := postUnlock(r, "192.168.0.20:50000", "000000", nil)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt 20: got %d, want 429; body=%s", w.Code, w.Body.String())
	}

	// 冷却期内换新 IP 仍被拦截
	w = postUnlock(r, "192.168.0.21:50000", "000000", nil)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt 21: got %d, want 429; body=%s", w.Code, w.Body.String())
	}
}
