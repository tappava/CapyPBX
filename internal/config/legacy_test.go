package config

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for n, c := range files {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func check(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	for n, c := range want {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if c == "" {
			if err == nil {
				t.Errorf("%s still exists", n)
			}
			continue
		}
		if string(b) != c {
			t.Errorf("%s = %q (%v), want %q", n, b, err, c)
		}
	}
}

func TestAdoptLegacyFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"telefonanlage.db": "db", "telefonanlage.db-wal": "wal", "telefonanlage.db-shm": "shm",
		"telefonanlage.json": `{"sip":{"realm":"telefonanlage"}}`, "master.key": "key",
		"logs/telefonanlage.log": "log", "logs/telefonanlage-2026-12-01.log.gz": "old log",
	})
	if ok, err := AdoptLegacyFiles(dir); !ok || err != nil {
		t.Fatal(ok, err)
	}
	check(t, dir, map[string]string{
		"capypbx.db": "db", "capypbx.db-wal": "wal", "capypbx.db-shm": "shm", "master.key": "key",
		"logs/capypbx.log": "log", "logs/capypbx-2026-12-01.log.gz": "old log",
		"telefonanlage.db": "", "telefonanlage.db-wal": "", "telefonanlage.json": "",
	})
	cfg, err := Load(dir)
	if err != nil || cfg.SIP.Realm != "telefonanlage" {
		t.Fatalf("the realm of an existing installation must stay: %q %v", cfg.SIP.Realm, err)
	}
	if ok, err := AdoptLegacyFiles(dir); ok || err != nil {
		t.Fatal("second run must do nothing", ok, err)
	}
}

func TestAdoptLegacyFilesNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"telefonanlage.db": "old", "telefonanlage.db-wal": "old wal", "capypbx.db": "new", "telefonanlage.json": "old", "capypbx.json": "new"})
	if ok, err := AdoptLegacyFiles(dir); ok || err != nil {
		t.Fatal(ok, err)
	}
	check(t, dir, map[string]string{"telefonanlage.db": "old", "capypbx.db": "new", "capypbx.db-wal": "", "capypbx.json": "new"})
}
