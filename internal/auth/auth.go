// Package auth controls access to the API: admin logins with sessions for the
// web UI and API keys with permissions for third-party software.
//
// Both paths end in the same check: every API operation requires a
// permission (scope), and the caller must have it. The web UI has no
// special access.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"capypbx/internal/store"
)

// Permissions (scopes). A key with "admin" may do everything.
const (
	ScopeRead  = "read"  // read everything
	ScopeCalls = "calls" // control calls
	ScopeAdmin = "admin" // change configuration
)

// AllScopes in the order used by the web UI.
var AllScopes = []string{ScopeRead, ScopeCalls, ScopeAdmin}

// Roles of web UI logins and the permissions they grant.
const (
	RoleAdmin    = "admin"    // everything
	RoleOperator = "operator" // see everything, control calls
	RoleViewer   = "viewer"   // see everything
)

// Roles in the order used by the web UI.
var Roles = []string{RoleAdmin, RoleOperator, RoleViewer}

// RoleScopes returns the permissions of a role (unknown roles get read only).
func RoleScopes(role string) []string {
	switch role {
	case RoleAdmin:
		return []string{ScopeAdmin}
	case RoleOperator:
		return []string{ScopeRead, ScopeCalls}
	}
	return []string{ScopeRead}
}

// SessionTTL is how long a session stays valid without activity.
const SessionTTL = 12 * time.Hour

// CookieName is the name of the session cookie.
const CookieName = "tfa_session"

// KeyPrefix precedes every API key so it can be recognized in logs.
const KeyPrefix = "tfa_"

// AgentKeyPrefix precedes the keys of AI agents. They only work for MCP; the
// API rejects them, so an agent cannot get around the limits of its tools.
const AgentKeyPrefix = "tfm_"

// Principal is an authenticated caller.
type Principal struct {
	Kind     string // "user", "apikey" or "agent" (only inside the process)
	ID       int64
	Name     string
	Language string
	Scopes   []string
}

// Has checks a permission. admin includes all others.
func (p *Principal) Has(scope string) bool {
	if p == nil {
		return false
	}
	return slices.Contains(p.Scopes, ScopeAdmin) || slices.Contains(p.Scopes, scope)
}

// Actor is the name for the audit log.
func (p *Principal) Actor() string {
	if p == nil {
		return "system"
	}
	switch p.Kind {
	case "apikey":
		return "api-key:" + p.Name
	case "agent":
		return "agent:" + p.Name
	}
	return p.Name
}

type ctxKey struct{}

// WithPrincipal attaches the caller to the context.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// FromContext returns the caller or nil.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

type internalKey struct{}

// WithInternal marks a request that the PBX makes to its own API in the same
// process, on behalf of p. Requests from the network can never carry this.
func WithInternal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, internalKey{}, p)
}

// InternalFrom returns the caller set by WithInternal or nil.
func InternalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(internalKey{}).(*Principal)
	return p
}

// ErrInvalid stands for wrong credentials.
var ErrInvalid = errors.New("invalid credentials")

// Service checks logins, sessions and keys.
type Service struct {
	st *store.Store
}

// New creates the service.
func New(st *store.Store) *Service { return &Service{st: st} }

// HashPassword creates a bcrypt hash.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// dummyHash makes unknown users take just as long.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)

// Login checks user name and password and creates a session.
// Returns the plain text token for the cookie.
func (s *Service) Login(ctx context.Context, username, password, remote, ua string) (string, store.User, error) {
	u, err := s.st.GetUserByName(ctx, strings.TrimSpace(username))
	if errors.Is(err, store.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return "", u, ErrInvalid
	}
	if err != nil {
		return "", u, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return "", u, ErrInvalid
	}
	token := randomToken(32)
	if err := s.st.CreateSession(ctx, hashToken(token), u.ID, remote, ua, time.Now().UTC().Add(SessionTTL)); err != nil {
		return "", u, err
	}
	_ = s.st.TouchLogin(ctx, u.ID)
	return token, u, nil
}

// VerifyPassword checks a login's password without creating a session.
func (s *Service) VerifyPassword(ctx context.Context, username, password string) error {
	u, err := s.st.GetUserByName(ctx, username)
	if err != nil {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return ErrInvalid
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return ErrInvalid
	}
	return nil
}

// Logout ends a session.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.st.DeleteSession(ctx, hashToken(token))
}

// FromSession checks a session token and extends the session.
func (s *Service) FromSession(ctx context.Context, token string) (*Principal, error) {
	if token == "" {
		return nil, ErrInvalid
	}
	se, err := s.st.GetSession(ctx, hashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	u, err := s.st.GetUser(ctx, se.UserID)
	if err != nil {
		return nil, ErrInvalid
	}
	// Only extend when more than a minute has passed, to save writes.
	if newExp := time.Now().UTC().Add(SessionTTL); newExp.Sub(se.ExpiresAt) > time.Minute {
		_ = s.st.ExtendSession(ctx, se.ID, newExp)
	}
	return &Principal{Kind: "user", ID: u.ID, Name: u.Username, Language: u.Language, Scopes: RoleScopes(u.Role)}, nil
}

// CreateKey creates a new API key. The plain text is returned only
// here, once, and stored nowhere.
func (s *Service) CreateKey(ctx context.Context, name string, scopes []string, createdBy int64) (string, store.APIKey, error) {
	for _, sc := range scopes {
		if !slices.Contains(AllScopes, sc) {
			return "", store.APIKey{}, errors.New("unknown permission " + sc)
		}
	}
	prefix := strings.ToLower(randomHex(4))
	secret := randomToken(24)
	plain := KeyPrefix + prefix + "_" + secret
	k := store.APIKey{Name: name, Prefix: prefix, KeyHash: hashToken(plain), Scopes: scopes}
	if err := s.st.CreateAPIKey(ctx, &k, createdBy); err != nil {
		return "", k, err
	}
	return plain, k, nil
}

// FromAPIKey checks a key of the form tfa_<prefix>_<secret>.
func (s *Service) FromAPIKey(ctx context.Context, plain string) (*Principal, error) {
	rest, ok := strings.CutPrefix(plain, KeyPrefix)
	if !ok {
		return nil, ErrInvalid
	}
	prefix, _, ok := strings.Cut(rest, "_")
	if !ok {
		return nil, ErrInvalid
	}
	k, err := s.st.GetAPIKeyByPrefix(ctx, prefix)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(k.KeyHash), []byte(hashToken(plain))) != 1 {
		return nil, ErrInvalid
	}
	if k.LastUsedAt == nil || time.Since(*k.LastUsedAt) > time.Minute {
		_ = s.st.TouchAPIKey(ctx, k.ID)
	}
	return &Principal{Kind: "apikey", ID: k.ID, Name: k.Name, Scopes: k.Scopes}, nil
}

// CreateAgentKey creates an AI agent with a new key (plain text returned once).
func (s *Service) CreateAgentKey(ctx context.Context, a store.AIAgent, createdBy int64) (string, store.AIAgent, error) {
	a.Prefix = randomHex(4)
	plain := AgentKeyPrefix + a.Prefix + "_" + randomToken(24)
	a.KeyHash = hashToken(plain)
	err := s.st.CreateAIAgent(ctx, &a, createdBy)
	return plain, a, err
}

// FromAgentKey checks a key of the form tfm_<prefix>_<secret>.
func (s *Service) FromAgentKey(ctx context.Context, plain string) (store.AIAgent, error) {
	rest, ok := strings.CutPrefix(plain, AgentKeyPrefix)
	if !ok {
		return store.AIAgent{}, ErrInvalid
	}
	prefix, _, ok := strings.Cut(rest, "_")
	if !ok {
		return store.AIAgent{}, ErrInvalid
	}
	a, err := s.st.GetAIAgentByPrefix(ctx, prefix)
	if errors.Is(err, store.ErrNotFound) {
		return a, ErrInvalid
	}
	if err != nil {
		return a, err
	}
	if subtle.ConstantTimeCompare([]byte(a.KeyHash), []byte(hashToken(plain))) != 1 {
		return store.AIAgent{}, ErrInvalid
	}
	if a.LastUsedAt == nil || time.Since(*a.LastUsedAt) > time.Minute {
		_ = s.st.TouchAIAgent(ctx, a.ID)
	}
	return a, nil
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}
