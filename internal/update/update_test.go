package update

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"capypbx/internal/store"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.0.0", "0.9.9", true},
		{"v1.2.0", "1.1.9", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.0.0-beta.2", true},
		{"1.0.0-beta.2", "1.0.0-beta.1", true},
		{"1.0.0-beta.10", "1.0.0-beta.9", true},
		{"1.0.0-rc.1", "1.0.0-beta.9", true},
		{"1.0.0-alpha", "1.0.0-alpha.1", false},
		{"0.9.0", "1.0.0", false},
		{"1.0.0", "0.1.0-dev", true},
		{"1.0.0", "f2922d5-dirty", false},
		{"garbage", "1.0.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"tag_name":"v1.2.0","html_url":"https://example.org/r/1.2.0","body":"notes"}`)
	}))
	defer srv.Close()
	old := ReleasesURL
	ReleasesURL = srv.URL
	defer func() { ReleasesURL = old }()

	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), "1.1.0")
	got := s.Check(context.Background())
	if !got.Available || got.Latest != "1.2.0" || got.URL == "" || !got.Enabled {
		t.Fatalf("status %+v", got)
	}
	if err := s.SetEnabled(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if s.Status(context.Background()).Enabled {
		t.Fatal("still enabled")
	}
}
