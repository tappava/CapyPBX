package security

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"capypbx/internal/events"
	"capypbx/internal/store"
)

func newGuard(t *testing.T) (*Guard, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	g, err := New(ctx, st, events.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return g, st
}

func TestBanAfterFiveAttempts(t *testing.T) {
	ctx := context.Background()
	g, st := newGuard(t)
	ip := "203.0.113.7"
	for i := 1; i <= 4; i++ {
		if g.Fail(ctx, ScopeSIP, ip+":5060", "wrong password") {
			t.Fatalf("attempt %d already banned", i)
		}
	}
	if g.IsBanned(ip) {
		t.Fatal("banned after 4 attempts")
	}
	if !g.Fail(ctx, ScopeSIP, ip, "wrong password") {
		t.Fatal("5th attempt did not ban")
	}
	if !g.IsBanned(ip + ":1234") {
		t.Fatal("ip is not banned")
	}
	bans, _ := st.ActiveBans(ctx)
	if len(bans) != 1 || bans[0].Attempts != 5 || bans[0].Scope != ScopeSIP {
		t.Fatalf("ban in db: %+v", bans)
	}
}

func TestSuccessResetsCounter(t *testing.T) {
	ctx := context.Background()
	g, _ := newGuard(t)
	ip := "203.0.113.8"
	for i := 0; i < 4; i++ {
		g.Fail(ctx, ScopeWeb, ip, "x")
	}
	g.Success(ScopeWeb, ip)
	for i := 0; i < 4; i++ {
		if g.Fail(ctx, ScopeWeb, ip, "x") {
			t.Fatal("counter was not reset")
		}
	}
}

func TestWindowExpires(t *testing.T) {
	ctx := context.Background()
	g, _ := newGuard(t)
	now := time.Now()
	g.now = func() time.Time { return now }
	ip := "203.0.113.9"
	for i := 0; i < 4; i++ {
		g.Fail(ctx, ScopeSIP, ip, "x")
	}
	now = now.Add(11 * time.Minute) // window is 10 minutes
	if g.Fail(ctx, ScopeSIP, ip, "x") {
		t.Fatal("old attempts should have expired")
	}
}

func TestAllowlistAndLoopback(t *testing.T) {
	ctx := context.Background()
	g, st := newGuard(t)
	if err := st.AddAllow(ctx, &store.AllowEntry{CIDR: "192.168.1.0/24"}); err != nil {
		t.Fatal(err)
	}
	if err := g.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		g.Fail(ctx, ScopeSIP, "192.168.1.50", "x")
		g.Fail(ctx, ScopeSIP, "127.0.0.1", "x")
	}
	if g.IsBanned("192.168.1.50") || g.IsBanned("127.0.0.1") {
		t.Fatal("allowlisted ip was banned")
	}
}

func TestEscalationAndUnban(t *testing.T) {
	ctx := context.Background()
	g, st := newGuard(t)
	ip := "198.51.100.1"
	ban := func() {
		for i := 0; i < 5; i++ {
			g.Fail(ctx, ScopeSIP, ip, "x")
		}
	}
	ban()
	if err := g.Unban(ctx, ip, "admin"); err != nil {
		t.Fatal(err)
	}
	if g.IsBanned(ip) {
		t.Fatal("still banned after unban")
	}
	ban()
	bans, _ := st.ActiveBans(ctx)
	if len(bans) != 1 || bans[0].Strikes != 2 {
		t.Fatalf("second ban: %+v", bans)
	}
	d := bans[0].BannedUntil.Sub(bans[0].CreatedAt)
	if d < 29*time.Minute || d > 31*time.Minute {
		t.Fatalf("second ban should last 30 min, is %v", d)
	}
}

func TestBanDuration(t *testing.T) {
	r := store.BanRule{BanSeconds: 900, MaxBanSeconds: 3600}
	cases := map[int]time.Duration{1: 15 * time.Minute, 2: 30 * time.Minute, 3: time.Hour, 10: time.Hour}
	for strikes, want := range cases {
		if got := BanDuration(r, strikes); got != want {
			t.Errorf("strikes %d: %v, want %v", strikes, got, want)
		}
	}
}

func TestPermanent(t *testing.T) {
	ctx := context.Background()
	g, _ := newGuard(t)
	b, err := g.BanManual(ctx, "198.51.100.2", "scanner")
	if err != nil {
		t.Fatal(err)
	}
	g.now = func() time.Time { return time.Now().Add(365 * 24 * time.Hour) }
	if !g.IsBanned("198.51.100.2") {
		t.Fatal("permanent ban expired")
	}
	_ = b
}
