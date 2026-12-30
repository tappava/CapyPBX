package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/auth"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

type LoginIn struct {
	Body struct {
		Username string `json:"username" minLength:"1" maxLength:"100" example:"admin"`
		Password string `json:"password" minLength:"1" maxLength:"200"`
	}
}

type Me struct {
	ID          int64    `json:"id"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	Language    string   `json:"language"`
	Kind        string   `json:"kind" enum:"user,apikey"`
	Scopes      []string `json:"scopes"`
}

type LoginOut struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      Me
}

type LogoutOut struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type MeOut struct{ Body Me }

type LanguageIn struct {
	Body struct {
		Language string `json:"language" example:"de"`
	}
}

type PasswordIn struct {
	Body struct {
		Current string `json:"current_password" minLength:"1"`
		New     string `json:"new_password" minLength:"10" maxLength:"200"`
	}
}

func (a *API) sessionCookie(ctx context.Context, value string, maxAge int) http.Cookie {
	// Secure is set as soon as the web UI runs over HTTPS (stage 6).
	_ = ctx
	return http.Cookie{
		Name: auth.CookieName, Value: value, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAge,
	}
}

func (a *API) registerAuth() {
	huma.Register(a.huma, op(http.MethodPost, "/auth/login", "login", "Log in (sets the session cookie)", "Authentication", ""),
		func(ctx context.Context, in *LoginIn) (*LoginOut, error) {
			ip := remoteIP(ctx)
			if a.Guard.IsBanned(ip) {
				return nil, a.errorf(ctx, http.StatusForbidden, "api.error.banned")
			}
			token, u, err := a.Auth.Login(ctx, in.Body.Username, in.Body.Password, ip, "")
			if errors.Is(err, auth.ErrInvalid) {
				banned := a.Guard.Fail(ctx, security.ScopeWeb, ip, "wrong password for "+in.Body.Username)
				a.Log.Warn("login failed", "user", in.Body.Username, "ip", ip, "banned", banned)
				return nil, a.errorf(ctx, http.StatusUnauthorized, "api.error.login_failed")
			}
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.Guard.Success(security.ScopeWeb, ip)
			a.Log.Info("login", "user", u.Username, "ip", ip)
			_ = a.Store.Audit(ctx, store.AuditEntry{Actor: u.Username, Action: "login", Entity: "session", RemoteAddr: ip})
			return &LoginOut{
				SetCookie: a.sessionCookie(ctx, token, int(auth.SessionTTL/time.Second)),
				Body:      Me{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Language: u.Language, Kind: "user", Scopes: auth.RoleScopes(u.Role)},
			}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/auth/logout", "logout", "Log out", "Authentication", ""),
		func(ctx context.Context, in *struct {
			Session string `cookie:"tfa_session"`
		}) (*LogoutOut, error) {
			if in.Session != "" {
				_ = a.Auth.Logout(ctx, in.Session)
			}
			return &LogoutOut{SetCookie: a.sessionCookie(ctx, "", -1)}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/auth/me", "get-me", "Who am I?", "Authentication", "read"),
		func(ctx context.Context, _ *struct{}) (*MeOut, error) {
			p := auth.FromContext(ctx)
			me := Me{ID: p.ID, Username: p.Name, Language: lang(ctx), Kind: p.Kind, Scopes: p.Scopes}
			if p.Kind == "user" {
				if u, err := a.Store.GetUser(ctx, p.ID); err == nil {
					me.DisplayName, me.Language = u.DisplayName, u.Language
				}
			}
			return &MeOut{Body: me}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/auth/me/language", "set-my-language", "Change own language", "Authentication", "read"),
		func(ctx context.Context, in *LanguageIn) (*Empty, error) {
			p := auth.FromContext(ctx)
			if p.Kind != "user" {
				return nil, a.errorf(ctx, http.StatusBadRequest, "api.error.only_users")
			}
			if !a.I18n.Has(in.Body.Language) {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.unknown_language", "language", in.Body.Language)
			}
			if err := a.Store.SetUserLanguage(ctx, p.ID, in.Body.Language); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/auth/me/password", "set-my-password", "Change own password", "Authentication", "read"),
		func(ctx context.Context, in *PasswordIn) (*Empty, error) {
			p := auth.FromContext(ctx)
			if p.Kind != "user" {
				return nil, a.errorf(ctx, http.StatusBadRequest, "api.error.only_users")
			}
			if err := a.Auth.VerifyPassword(ctx, p.Name, in.Body.Current); err != nil {
				a.Guard.Fail(ctx, security.ScopeWeb, remoteIP(ctx), "wrong current password")
				return nil, a.errorf(ctx, http.StatusForbidden, "api.error.wrong_password")
			}
			h, err := auth.HashPassword(in.Body.New)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SetUserPassword(ctx, p.ID, h); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "user_password", strconv.FormatInt(p.ID, 10), "")
			return &Empty{}, nil
		})
}

// --- API keys ---

type APIKeyOut struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix" doc:"Identifying part of the key (tfa_<prefix>_...)"`
	Scopes     []string   `json:"scopes"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

func keyOut(k store.APIKey) APIKeyOut {
	return APIKeyOut{ID: k.ID, Name: k.Name, Prefix: k.Prefix, Scopes: k.Scopes, LastUsedAt: k.LastUsedAt, RevokedAt: k.RevokedAt, CreatedAt: k.CreatedAt}
}

type APIKeyListOut struct{ Body []APIKeyOut }

type APIKeyCreateIn struct {
	Body struct {
		Name   string   `json:"name" minLength:"1" maxLength:"100" example:"Desktop app"`
		Scopes []string `json:"scopes" minItems:"1" enum:"read,calls,admin" example:"[\"read\"]"`
	}
}

type APIKeyCreateOut struct {
	Body struct {
		APIKeyOut
		Key string `json:"key" doc:"The key in plain text. Shown only this once."`
	}
}

func (a *API) registerAPIKeys() {
	huma.Register(a.huma, op(http.MethodGet, "/api-keys", "list-api-keys", "List API keys", "API keys", "admin"),
		func(ctx context.Context, _ *struct{}) (*APIKeyListOut, error) {
			keys, err := a.Store.ListAPIKeys(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			out := &APIKeyListOut{Body: []APIKeyOut{}}
			for _, k := range keys {
				out.Body = append(out.Body, keyOut(k))
			}
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/api-keys", "create-api-key", "Create API key", "API keys", "admin"),
		func(ctx context.Context, in *APIKeyCreateIn) (*APIKeyCreateOut, error) {
			var by int64
			if p := auth.FromContext(ctx); p.Kind == "user" {
				by = p.ID
			}
			plain, k, err := a.Auth.CreateKey(ctx, in.Body.Name, in.Body.Scopes, by)
			if err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_scopes")
			}
			a.audit(ctx, "create", "api_key", strconv.FormatInt(k.ID, 10), k.Name)
			out := &APIKeyCreateOut{}
			out.Body.APIKeyOut = keyOut(k)
			out.Body.Key = plain
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/api-keys/{id}", "revoke-api-key", "Revoke API key", "API keys", "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.RevokeAPIKey(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.api_key_not_found")
			}
			a.audit(ctx, "delete", "api_key", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})
}
