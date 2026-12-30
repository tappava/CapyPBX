package auth

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"capypbx/internal/store"
)

func setup(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st), st
}

func TestLoginAndSession(t *testing.T) {
	ctx := context.Background()
	s, st := setup(t)
	h, _ := HashPassword("geheim123")
	if err := st.CreateUser(ctx, &store.User{Username: "admin", PasswordHash: h, Language: "de", Role: "admin"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "admin", "falsch", "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, err := s.Login(ctx, "niemand", "x", "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown user: %v", err)
	}
	tok, _, err := s.Login(ctx, "Admin", "geheim123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.FromSession(ctx, tok)
	if err != nil || p.Name != "admin" || !p.Has(ScopeAdmin) {
		t.Fatalf("session: %v %+v", err, p)
	}
	_ = s.Logout(ctx, tok)
	if _, err := s.FromSession(ctx, tok); err == nil {
		t.Fatal("session valid after logout")
	}
}

func TestAPIKeys(t *testing.T) {
	ctx := context.Background()
	s, st := setup(t)
	plain, k, err := s.CreateKey(ctx, "Desktop", []string{ScopeRead}, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.FromAPIKey(ctx, plain)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Has(ScopeRead) || p.Has(ScopeAdmin) || p.Has(ScopeCalls) {
		t.Fatalf("wrong permissions: %+v", p.Scopes)
	}
	if _, err := s.FromAPIKey(ctx, plain+"x"); err == nil {
		t.Fatal("wrong key accepted")
	}
	if err := st.RevokeAPIKey(ctx, k.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FromAPIKey(ctx, plain); err == nil {
		t.Fatal("revoked key accepted")
	}
	if _, _, err := s.CreateKey(ctx, "x", []string{"root"}, 0); err == nil {
		t.Fatal("unknown permission accepted")
	}
}
