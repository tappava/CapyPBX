package mcp

import (
	"context"
	"net/http"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"capypbx/internal/security"
	"capypbx/internal/store"
)

type sessionKey struct{}

const maxRequest = 256 << 10

func (s *Service) newHandler() http.Handler {
	cache := sdk.NewSchemaCache()
	// Stateless: every request carries its key, so switching an agent or the
	// whole access off takes effect right away.
	return sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		x, ok := r.Context().Value(sessionKey{}).(session)
		if !ok {
			return nil
		}
		srv := newServer(s.version, cache)
		x.addTools(srv)
		return srv
	}, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxRequest})
}

// ServeHTTP serves MCP at /mcp, for the local network only.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	set, err := s.Settings(r.Context())
	if err != nil {
		s.log.Error("agent settings", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !set.Enabled {
		http.Error(w, "access for AI agents is switched off", http.StatusNotFound)
		return
	}
	ip := security.HostOnly(r.RemoteAddr)
	if why := localRequest(r); why != "" {
		s.log.Warn("agent request refused", "ip", ip, "host", r.Host, "reason", why)
		http.Error(w, "only available in the local network", http.StatusForbidden)
		return
	}
	a, ok := s.agent(r, ip)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="capypbx"`)
		http.Error(w, "missing or invalid agent key", http.StatusUnauthorized)
		return
	}
	x := session{s: s, a: a, remote: r.RemoteAddr, mask: set.MaskNumbers}
	s.handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, x)))
}

func (s *Service) agent(r *http.Request, ip string) (store.AIAgent, bool) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || key == "" {
		return store.AIAgent{}, false
	}
	a, err := s.auth.FromAgentKey(r.Context(), key)
	if err != nil {
		if s.guard != nil {
			s.guard.Fail(r.Context(), security.ScopeAPI, ip, "invalid agent key")
		}
		return a, false
	}
	return a, true
}
