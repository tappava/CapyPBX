package mcp

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"capypbx/internal/security"
)

// Headers that proxies and tunnels add. A direct connection from the local
// network has none of them.
var proxyHeaders = []string{"Forwarded", "Via", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip",
	"Cf-Connecting-Ip", "Cf-Ray", "True-Client-Ip", "Tailscale-User-Login", "Tailscale-Funnel-Request", "Ngrok-Trace-Id"}

// Name endings that home routers and small networks use for local names.
var localSuffixes = []string{".local", ".localhost", ".lan", ".home", ".home.arpa", ".internal", ".intranet", ".fritz.box"}

// localAddr reports whether an address belongs to this computer or a private network.
func localAddr(addr string) bool {
	ip, err := netip.ParseAddr(security.HostOnly(addr))
	if err != nil {
		return false
	}
	ip = ip.Unmap().WithZone("")
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// localHost reports whether the name in the Host header is a local one. It
// keeps out public names that point here, also through DNS rebinding.
func localHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if host == "" {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return localAddr(host)
	}
	if !strings.Contains(host, ".") {
		return true
	}
	for _, s := range localSuffixes {
		if strings.HasSuffix(host, s) {
			return true
		}
	}
	return false
}

// localRequest returns why a request does not come straight from the local
// network ("" = it does).
func localRequest(r *http.Request) string {
	if !localAddr(r.RemoteAddr) {
		return "not a local address"
	}
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return "came through a proxy or tunnel"
		}
	}
	if !localHost(r.Host) {
		return "not a local host name"
	}
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || !strings.EqualFold(u.Host, r.Host) {
			return "from a web page of another site"
		}
	}
	return ""
}
