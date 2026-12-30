package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestMigrationsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for i := 0; i < 2; i++ {
		s, err := Open(context.Background(), path)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		s.Close()
	}
}

func TestExtensionCRUD(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	e := Extension{Number: "101", Name: "Anna", Language: "de", SIPPasswordEnc: "x", SIPHA1: "y", Enabled: true, Codecs: []string{"g722", "pcma"}}
	if err := s.CreateExtension(ctx, &e); err != nil {
		t.Fatal(err)
	}
	dup := e
	if err := s.CreateExtension(ctx, &dup); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate number: %v", err)
	}
	got, err := s.GetExtensionByNumber(ctx, "101")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Anna" || len(got.Codecs) != 2 || got.Codecs[0] != "g722" {
		t.Fatalf("unexpected: %+v", got)
	}
	got.Codecs = []string{"opus"}
	got.DND = true
	if err := s.UpdateExtension(ctx, &got); err != nil {
		t.Fatal(err)
	}
	got2, _ := s.GetExtension(ctx, got.ID)
	if !got2.DND || len(got2.Codecs) != 1 {
		t.Fatalf("update missing: %+v", got2)
	}
	if err := s.TouchDevice(ctx, got.ID, "", "Yealink SIP-T46U 108.86.0.20", "udp", "192.168.1.20"); err != nil {
		t.Fatal(err)
	}
	devs, _ := s.ListDevices(ctx)
	if len(devs) != 1 || devs[0].Model != "T46U" || devs[0].Firmware != "108.86.0.20" {
		t.Fatalf("device: %+v", devs)
	}
	if err := s.DeleteExtension(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetExtension(ctx, got.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestBans(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	rules, err := s.ListBanRules(ctx)
	if err != nil || len(rules) != len(DefaultBanRules) {
		t.Fatalf("rules: %v %d", err, len(rules))
	}
	until := time.Now().Add(time.Hour)
	b := Ban{IP: "203.0.113.5", Scope: "sip", Strikes: 1, BannedUntil: &until}
	if err := s.InsertBan(ctx, &b); err != nil {
		t.Fatal(err)
	}
	act, _ := s.ActiveBans(ctx)
	if len(act) != 1 {
		t.Fatalf("active: %d", len(act))
	}
	if n, _ := s.LiftBansForIP(ctx, "203.0.113.5", "admin"); n != 1 {
		t.Fatalf("lift: %d", n)
	}
	act, _ = s.ActiveBans(ctx)
	if len(act) != 0 {
		t.Fatalf("active after lifting: %d", len(act))
	}
	if n, _ := s.StrikesFor(ctx, "203.0.113.5"); n != 1 {
		t.Fatalf("strikes: %d", n)
	}
}

func TestCallRecordFilter(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	now := time.Now().UTC()
	add := func(dir, from, name, to, result string, ago time.Duration, rec string) {
		t.Helper()
		if err := s.InsertCallRecord(ctx, &CallRecord{CallID: from + to + result, Direction: dir, FromNumber: from, FromName: name, ToNumber: to,
			Result: result, StartedAt: now.Add(-ago), Recording: rec}); err != nil {
			t.Fatal(err)
		}
	}
	add("internal", "101", "Anna", "102", "no_answer", 0, "")
	add("inbound", "0301234", "Bakery 100%", "101", "answered", time.Minute, "x.wav")
	add("inbound", "0305678", "", "101", "no_answer", 2*time.Minute, "")
	add("inbound", "0305678", "", "101", "cancelled", 72*time.Hour, "")
	add("inbound", "0900111", "", "101", "blocked", 3*time.Minute, "")
	add("outbound", "102", "Ben", "0301234", "busy", 4*time.Minute, "")

	since := now.Add(-time.Hour)
	for _, c := range []struct {
		name string
		f    CallFilter
		want int
	}{
		{"all", CallFilter{}, 6},
		{"limit", CallFilter{Limit: 2}, 2},
		{"number", CallFilter{Number: "0301234"}, 2},
		{"search number", CallFilter{Search: "0305"}, 2},
		{"search name, any case", CallFilter{Search: "bakery"}, 1},
		{"percent is no wildcard", CallFilter{Search: "%"}, 1},
		{"underscore is no wildcard", CallFilter{Search: "_"}, 0},
		{"direction", CallFilter{Direction: "outbound"}, 1},
		{"answered", CallFilter{Answered: true}, 1},
		{"missed", CallFilter{Missed: true}, 2},
		{"missed since", CallFilter{Missed: true, Since: since}, 1},
		{"recorded", CallFilter{Recorded: true}, 1},
	} {
		if c.f.Limit == 0 {
			c.f.Limit = 100
		}
		got, err := s.FindCallRecords(ctx, c.f)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got) != c.want {
			t.Errorf("%s: got %d calls, want %d", c.name, len(got), c.want)
		}
	}
	// the number on the dashboard and the list behind it must agree
	st, err := s.Stats(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if st.MissedToday != 1 {
		t.Errorf("missed on the dashboard: %d, want 1", st.MissedToday)
	}
}
