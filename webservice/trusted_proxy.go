package webservice

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
)

func parseTrustedProxies(raw []string) ([]string, []netip.Prefix, error) {
	cleaned := make([]string, 0, len(raw))
	prefixes := make([]netip.Prefix, 0, len(raw))

	for _, entry := range raw {
		s := strings.TrimSpace(entry)
		if s == "" {
			continue
		}

		if p, err := netip.ParsePrefix(s); err == nil {
			p = p.Masked()
			if p.Bits() == 0 {
				return nil, nil, fmt.Errorf("insecure trusted_proxies entry %q: wildcard CIDR is not allowed", s)
			}
			if p.Addr().Is4In6() {
				return nil, nil, fmt.Errorf("trusted_proxies entry %q: use plain IPv4 CIDR instead of IPv4-mapped IPv6", s)
			}
			cleaned = append(cleaned, p.String())
			prefixes = append(prefixes, p)
			continue
		}

		addr, err := netip.ParseAddr(s)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid trusted_proxies entry %q: %w", s, err)
		}
		addr = addr.Unmap()
		if addr.IsUnspecified() {
			return nil, nil, fmt.Errorf("insecure trusted_proxies entry %q: unspecified address is not allowed", s)
		}
		p := netip.PrefixFrom(addr, addr.BitLen())
		cleaned = append(cleaned, addr.String())
		prefixes = append(prefixes, p)
	}

	return cleaned, prefixes, nil
}

func (wm *WebMaster) configureTrustedProxies(r *gin.Engine) error {
	cleaned, prefixes, err := parseTrustedProxies(wm.configStore.Get().TrustedProxies)
	if err != nil {
		return err
	}
	if len(cleaned) == 0 {
		wm.trustedProxyPrefixes = nil
		return r.SetTrustedProxies(nil)
	}

	// 只信任 X-Forwarded-For，避免反代只覆盖 X-Real-IP 而漏掉客户端伪造的 X-Forwarded-For
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := r.SetTrustedProxies(cleaned); err != nil {
		return err
	}
	wm.trustedProxyPrefixes = prefixes
	return nil
}

func (wm *WebMaster) isTrustedProxy(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, p := range wm.trustedProxyPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func parseRemoteAddr(raw string) (netip.Addr, bool) {
	host := strings.TrimSpace(raw)
	if host == "" {
		return netip.Addr{}, false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func hasForwardingHeaders(h http.Header) bool {
	for _, name := range []string{"X-Forwarded-For", "X-Real-IP", "Forwarded"} {
		if len(h.Values(name)) > 0 {
			return true
		}
	}
	return false
}

// resolveUnlockClientIP 为 /api/unlock 解析客户端 IP，采用 fail-closed 策略：
//  1. 来源不在 trusted_proxies 内时，若携带转发头则直接拒绝（防未配置 trusted_proxies 时本机反代穿透成 127.0.0.1）；
//  2. 来源在 trusted_proxies 内时，必须存在合法 X-Forwarded-For，并合并多行头后从右向左取首个非可信代理 IP；
//     缺失、畸形（如带方括号或端口）或全部为代理 IP 时一律拒绝，不回退到 RemoteAddr。
func (wm *WebMaster) resolveUnlockClientIP(c *gin.Context) (string, bool) {
	remoteAddr, ok := parseRemoteAddr(c.Request.RemoteAddr)
	if !ok {
		return "", false
	}

	if !wm.isTrustedProxy(remoteAddr) {
		if hasForwardingHeaders(c.Request.Header) {
			return "", false
		}
		return remoteAddr.String(), true
	}

	// 合并所有 X-Forwarded-For 头行，避免 Header.Get 只取第一行而被伪造前缀绕过
	xffValues := c.Request.Header.Values("X-Forwarded-For")
	if len(xffValues) == 0 {
		return "", false
	}

	var parts []string
	for _, line := range xffValues {
		parts = append(parts, strings.Split(line, ",")...)
	}

	for i := len(parts) - 1; i >= 0; i-- {
		rawIP := strings.TrimSpace(parts[i])
		if rawIP == "" {
			return "", false
		}
		addr, err := netip.ParseAddr(rawIP)
		if err != nil {
			return "", false
		}
		addr = addr.Unmap()
		if wm.isTrustedProxy(addr) {
			continue
		}
		return addr.String(), true
	}

	return "", false
}
