package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"capypbx/internal/auth"
	"capypbx/internal/events"
	"capypbx/internal/security"
)

// handleEvents serves the live event stream over WebSocket.
// On connect, system.hello comes first with the status of all
// extensions, then each event individually.
func (a *API) handleEvents(w http.ResponseWriter, r *http.Request) {
	ip := security.HostOnly(r.RemoteAddr)
	if a.Guard.IsBanned(ip) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	authz := r.Header.Get("Authorization")
	if k := r.URL.Query().Get("api_key"); k != "" && authz == "" {
		authz = "Bearer " + k
	}
	cookie := ""
	if c, err := r.Cookie(auth.CookieName); err == nil {
		cookie = c.Value
	}
	p, _, _ := a.principal(r.Context(), authz, cookie, ip)
	if p == nil || !p.Has(auth.ScopeRead) {
		http.Error(w, a.I18n.T(a.I18n.FromAcceptLanguage(r.Header.Get("Accept-Language"), a.DefaultLang), "api.error.unauthorized"), http.StatusUnauthorized)
		return
	}
	// Browsers always send Origin with WebSockets; it must match the host.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	var filter func(string) bool
	if t := r.URL.Query().Get("types"); t != "" {
		want := strings.Split(t, ",")
		filter = func(ev string) bool {
			for _, w := range want {
				w = strings.TrimSpace(w)
				if w == ev || (strings.HasSuffix(w, ".*") && strings.HasPrefix(ev, strings.TrimSuffix(w, "*"))) {
					return true
				}
			}
			return false
		}
	}
	sub := a.Bus.Subscribe(256, filter)
	defer sub.Close()

	ctx := conn.CloseRead(r.Context())
	if err := a.writeEvent(ctx, conn, events.Event{Type: events.SystemHello, Time: time.Now().UTC(), Data: a.hello(ctx)}); err != nil {
		return
	}
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-sub.C:
			if !ok {
				return
			}
			if err := a.writeEvent(ctx, conn, ev); err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (a *API) hello(ctx context.Context) map[string]any {
	exts, _ := a.Store.ListExtensions(ctx)
	statuses := make([]any, 0, len(exts))
	for _, e := range exts {
		statuses = append(statuses, a.SIP.Status(e.Number, e.DND))
	}
	return map[string]any{"version": a.Version, "extensions": statuses, "calls": a.SIP.ActiveCalls()}
}

func (a *API) writeEvent(ctx context.Context, conn *websocket.Conn, ev events.Event) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, b)
}

func actor(ctx context.Context) string { return auth.FromContext(ctx).Actor() }
