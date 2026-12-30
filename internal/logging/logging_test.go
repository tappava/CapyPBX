package logging

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAreaLevels(t *testing.T) {
	var buf bytes.Buffer
	l, err := New(Options{Levels: map[string]string{"default": "warn", "sip": "debug"}, Extra: &buf})
	if err != nil {
		t.Fatal(err)
	}
	l.For("sip").Debug("sip-debug")
	l.For("http").Info("http-info")
	l.For("http").Warn("http-warn")
	out := buf.String()
	if !strings.Contains(out, "sip-debug") {
		t.Error("sip debug missing")
	}
	if strings.Contains(out, "http-info") {
		t.Error("http info should have been filtered")
	}
	if !strings.Contains(out, "http-warn") {
		t.Error("http warn missing")
	}
	if !strings.Contains(out, `"area":"sip"`) {
		t.Error("area field missing")
	}
}

func TestRotationAtMidnight(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 9, 23, 59, 0, 0, time.Local)
	r, err := NewRotatingFile(dir, "test", 30)
	if err != nil {
		t.Fatal(err)
	}
	r.now = func() time.Time { return now }
	r.day = now.Format(time.DateOnly)
	if _, err := r.Write([]byte("vorher\n")); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute) // 10.12., 00:01
	if _, err := r.Write([]byte("nachher\n")); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "test-2026-12-09.log.gz")); err != nil {
		t.Fatalf("rotated file missing: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "test.log"))
	if string(b) != "nachher\n" {
		t.Fatalf("current file contains %q", b)
	}
}

func TestCleanupOldFiles(t *testing.T) {
	dir := t.TempDir()
	r, err := NewRotatingFile(dir, "test", 7)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.now = func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local) }
	os.WriteFile(filepath.Join(dir, "test-2026-11-01.log.gz"), []byte("x"), 0o640)
	os.WriteFile(filepath.Join(dir, "test-2026-12-08.log.gz"), []byte("x"), 0o640)
	r.cleanup()
	if fileExists(filepath.Join(dir, "test-2026-11-01.log.gz")) {
		t.Error("old file was not deleted")
	}
	if !fileExists(filepath.Join(dir, "test-2026-12-08.log.gz")) {
		t.Error("new file was deleted")
	}
}
