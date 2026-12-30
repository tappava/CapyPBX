// Package api is the PBX's REST API under /api/v1. It is the only way into
// the PBX: the web UI, desktop software and third-party systems all use it
// the same way.
//
// Every endpoint is defined with Huma and typed inputs and outputs.
// This automatically produces the OpenAPI description (/api/openapi.json)
// and the interactive docs at /api/docs.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"capypbx/internal/auth"
	"capypbx/internal/backup"
	"capypbx/internal/config"
	"capypbx/internal/events"
	"capypbx/internal/i18n"
	"capypbx/internal/logging"
	"capypbx/internal/mcp"
	"capypbx/internal/provision"
	"capypbx/internal/secret"
	"capypbx/internal/security"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
	"capypbx/internal/update"
)

// Prefix of the current API version.
const Prefix = "/api/v1"

// Deps are the building blocks the API uses.
type Deps struct {
	Store       *store.Store
	Auth        *auth.Service
	Guard       *security.Guard
	Bus         *events.Bus
	SIP         *sipcore.Server
	I18n        *i18n.Catalog
	Secret      *secret.Box
	Prov        *provision.Service
	Backup      *backup.Service
	Update      *update.Service // nil in tests
	MCP         *mcp.Service    // access for AI agents
	Config      config.Config   // running startup configuration
	DataDir     string
	Restart     func() // restarts the PBX in the same process (nil = not possible)
	Logging     *logging.Logging
	Log         *slog.Logger
	Realm       string
	Version     string
	DefaultLang string
}

// API holds the Huma instance and the dependencies.
type API struct {
	Deps
	huma huma.API
}

type ctxKey int

const (
	keyRemote ctxKey = iota
	keyLang
	keyCookieAuth
	keyHost
)

// Mount attaches the API, OpenAPI and docs to mux.
func Mount(mux *http.ServeMux, d Deps) *API {
	cfg := huma.DefaultConfig("CapyPBX API", d.Version)
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "" // own docs, see registerDocs
	cfg.SchemasPath = "/api/schemas"
	cfg.Info.Description = "REST API of CapyPBX. Every function of the web UI is available here.\n\n" +
		"**Authentication:** session cookie after `POST /api/v1/auth/login` (web UI) or an API key in the header " +
		"`Authorization: Bearer tfa_...` (third-party software).\n\n" +
		"**Live events:** WebSocket at `GET /api/v1/events`. For clients that cannot set headers, " +
		"the key can also be passed as `?api_key=tfa_...`. Every message is a JSON object `{seq, type, time, data}`. " +
		"Types: `system.hello`, `extension.status`, `extension.changed`, `extension.deleted`, `call.started`, " +
		"`call.ringing`, `call.answered`, `call.ended`, `trunk.status`, `security.ban`, `security.unban`, " +
		"`voicemail.new`, `voicemail.changed`, `queue.status`, `prompt.changed`, `device.changed`, `contacts.changed`, `backup.changed`, `agent.changed`. Filter: `?types=extension.status,call.ended`.\n\n" +
		"**Language:** error messages come in the user's language or according to `Accept-Language`."
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {Type: "apiKey", In: "cookie", Name: auth.CookieName, Description: "Web UI session"},
		"apiKey":  {Type: "http", Scheme: "bearer", Description: "API key (tfa_...)"},
	}
	// The $schema fields in responses are just ballast for clients.
	cfg.CreateHooks = nil

	a := &API{Deps: d}
	a.huma = humago.New(mux, cfg)
	a.huma.UseMiddleware(a.middleware)

	a.registerSystem()
	a.registerAuth()
	a.registerAPIKeys()
	a.registerExtensions()
	a.registerCalls()
	a.registerSecurity()
	a.registerRouting()
	a.registerGroups()
	a.registerMedia()
	a.registerVoicemail()
	a.registerQueues()
	a.registerProvisioning()
	a.registerContacts()
	a.registerSettings()
	a.registerDashboard()
	a.registerBackups()
	a.registerUpdate()
	a.registerTimeControl()
	a.registerFeatures()
	a.registerPark()
	a.registerRecording()
	a.registerConferences()
	a.registerAgents()
	if a.SIP != nil {
		a.SIP.SetExtensionChangedHook(a.extensionChangedByPhone)
	}
	mux.HandleFunc("GET "+Prefix+"/events", a.handleEvents)
	registerDocs(mux)
	return a
}

// OpenAPI returns the description (for tests and code generators).
func (a *API) OpenAPI() *huma.OpenAPI { return a.huma.OpenAPI() }

// op builds an operation. scope "" = reachable without login.
func op(method, path, id, summary, tag, scope string) huma.Operation {
	o := huma.Operation{
		OperationID: id,
		Method:      method,
		Path:        Prefix + path,
		Summary:     summary,
		Tags:        []string{tag},
		Metadata:    map[string]any{"scope": scope},
	}
	if scope != "" {
		o.Security = []map[string][]string{{"session": {}}, {"apiKey": {}}}
		o.Description = "Requires the `" + scope + "` permission."
		o.Errors = []int{http.StatusUnauthorized, http.StatusForbidden}
	}
	return o
}

// middleware checks bans, authentication and permissions and sets the language.
func (a *API) middleware(ctx huma.Context, next func(huma.Context)) {
	remote := ctx.RemoteAddr()
	ip := security.HostOnly(remote)
	ctx = huma.WithValue(ctx, keyRemote, ip)
	ctx = huma.WithValue(ctx, keyHost, ctx.Host())
	lang := a.I18n.FromAcceptLanguage(ctx.Header("Accept-Language"), a.DefaultLang)

	scope, _ := ctx.Operation().Metadata["scope"].(string)
	p, cookieAuth, err := a.principal(ctx.Context(), ctx.Header("Authorization"), cookieValue(ctx), ip)
	if p != nil && p.Language != "" {
		lang = a.I18n.Resolve(p.Language)
	}
	ctx = huma.WithValue(ctx, keyLang, lang)
	if scope == "" {
		if p != nil {
			ctx = huma.WithContext(ctx, auth.WithPrincipal(ctx.Context(), p))
		}
		next(ctx)
		return
	}
	if p == nil {
		msg := a.I18n.T(lang, "api.error.unauthorized")
		if errors.Is(err, errBadKey) {
			msg = a.I18n.T(lang, "api.error.bad_api_key")
		}
		_ = huma.WriteErr(a.huma, ctx, http.StatusUnauthorized, msg)
		return
	}
	if !p.Has(scope) {
		_ = huma.WriteErr(a.huma, ctx, http.StatusForbidden, a.I18n.T(lang, "api.error.forbidden", "scope", scope))
		return
	}
	// CSRF protection: writes with a cookie only from the same origin.
	if cookieAuth && ctx.Method() != http.MethodGet && !sameOrigin(ctx) {
		_ = huma.WriteErr(a.huma, ctx, http.StatusForbidden, a.I18n.T(lang, "api.error.csrf"))
		return
	}
	ctx = huma.WithValue(ctx, keyCookieAuth, cookieAuth)
	ctx = huma.WithContext(ctx, auth.WithPrincipal(ctx.Context(), p))
	next(ctx)
}

var errBadKey = errors.New("bad api key")

// principal determines the caller from the API key or session cookie.
func (a *API) principal(ctx context.Context, authz, cookie, ip string) (*auth.Principal, bool, error) {
	if p := auth.InternalFrom(ctx); p != nil {
		return p, false, nil
	}
	if token, ok := strings.CutPrefix(authz, "Bearer "); ok {
		if strings.HasPrefix(token, auth.AgentKeyPrefix) {
			// Keys of AI agents only work for MCP. Not a failed attempt: an agent
			// that tries this must not get the computer it runs on banned.
			return nil, false, errBadKey
		}
		p, err := a.Auth.FromAPIKey(ctx, strings.TrimSpace(token))
		if err != nil {
			a.Guard.Fail(ctx, security.ScopeAPI, ip, "invalid api key")
			return nil, false, errBadKey
		}
		a.Guard.Success(security.ScopeAPI, ip)
		return p, false, nil
	}
	if cookie != "" {
		p, err := a.Auth.FromSession(ctx, cookie)
		if err == nil {
			return p, true, nil
		}
	}
	return nil, false, nil
}

func cookieValue(ctx huma.Context) string {
	c, err := huma.ReadCookie(ctx, auth.CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func sameOrigin(ctx huma.Context) bool {
	origin := ctx.Header("Origin")
	if origin == "" {
		// No Origin header (e.g. curl with a cookie): check Referer, otherwise allow.
		origin = ctx.Header("Referer")
		if origin == "" {
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, ctx.Host())
}

// --- helpers for handlers ---

func lang(ctx context.Context) string {
	l, _ := ctx.Value(keyLang).(string)
	return l
}

func remoteIP(ctx context.Context) string {
	ip, _ := ctx.Value(keyRemote).(string)
	return ip
}

// errorf returns a translated error.
func (a *API) errorf(ctx context.Context, status int, key string, args ...any) error {
	return huma.NewError(status, a.I18n.T(lang(ctx), key, args...))
}

// msg returns a text in the request's language.
func (a *API) msg(ctx context.Context, key string, args ...any) string {
	return a.I18n.T(lang(ctx), key, args...)
}

// storeErr translates database errors.
func (a *API) storeErr(ctx context.Context, err error, notFoundKey string) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return a.errorf(ctx, http.StatusNotFound, notFoundKey)
	case errors.Is(err, store.ErrConflict):
		return a.errorf(ctx, http.StatusConflict, "api.error.conflict")
	}
	a.Log.Error("database error", "err", err)
	return a.errorf(ctx, http.StatusInternalServerError, "api.error.internal")
}

// audit writes to the audit log.
func (a *API) audit(ctx context.Context, action, entity, id, details string) {
	p := auth.FromContext(ctx)
	if err := a.Store.Audit(ctx, store.AuditEntry{Actor: p.Actor(), Action: action, Entity: entity, EntityID: id, Details: details, RemoteAddr: remoteIP(ctx)}); err != nil {
		a.Log.Error("audit-log", "err", err)
	}
}

// Empty is a response without content.
type Empty struct{}

// IDPath is a path parameter {id}.
type IDPath struct {
	ID int64 `path:"id" minimum:"1"`
}
