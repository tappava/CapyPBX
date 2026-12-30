package mcp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Things that agents must never reach, whatever the level.
func TestTaboo(t *testing.T) {
	taboo := []string{"trunks", "routes", "passw", "credential", "users", "api-keys", "auth", "permission", "security", "bans", "firewall", "settings", "certificate",
		"backup", "restart", "update", "recording", "voicemail", "mailbox", "messages", "audio", "logs", "audit", "agents", "events", "firmware", "export", "import", "anonymous"}
	for _, r := range routes {
		for _, w := range taboo {
			if strings.Contains(r.path.String(), w) {
				t.Errorf("%s %s contains %q", r.method, r.path, w)
			}
		}
		for _, f := range r.fields {
			if f == "sip_password" || f == "host_pin" || f == "enabled" || f == "record" || f == "outbound_cid" {
				t.Errorf("%s %s: field %q", r.method, r.path, f)
			}
		}
	}
	for _, x := range []struct {
		method, path, body string
		level              level
		want               bool
	}{
		{"GET", "/extensions", "", levelRead, true},
		{"GET", "/call-records?missed=true", "", levelRead, true},
		{"GET", "/extensions/5/sip-credentials", "", levelApproved, false},
		{"GET", "/trunks", "", levelApproved, false},
		{"GET", "/call-records/5/recording", "", levelApproved, false},
		{"GET", "/extensions/../trunks", "", levelApproved, false},
		{"PATCH", "/extensions/5", `{"dnd":true}`, levelRead, false},
		{"PATCH", "/extensions/5", `{"dnd":true}`, levelChange, true},
		{"PATCH", "/extensions/5", `{"dnd":true,"sip_password":"12345678"}`, levelApproved, false},
		{"PATCH", "/extensions/5", `{"name":"x"}`, levelChange, false},
		{"PATCH", "/extensions/5", `{"name":"x"}`, levelApproved, true},
		{"POST", "/extensions", `{"number":"101","name":"x"}`, levelChange, false},
		{"DELETE", "/extensions/5", "", levelChange, false},
		{"POST", "/blocklist", `{"pattern":"1","action":"target","target":"5"}`, levelChange, false},
		{"POST", "/users", `{}`, levelApproved, false},
	} {
		if got := permitted(x.method, x.path, x.level, []byte(x.body)); got != x.want {
			t.Errorf("%s %s %s at level %d: %v", x.method, x.path, x.body, x.level, got)
		}
	}
}

func TestMask(t *testing.T) {
	for in, want := range map[string]string{"+49 171 1234567": "+49 171 123xxxx", "101": "101", "123456": "123456", "Anna 030/1234567 x": "Anna 030/123xxxx x",
		"2026-01-02T10:00:00+01:00": "2026-01-02T10:00:00+01:00"} {
		if got := cleanText(in, true); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestBundle(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "pbx")
	if err := os.WriteFile(exe, []byte("program"), 0o755); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := WriteBundle(&b, exe, "http://192.168.1.5:8080/mcp", "1.2.3"); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil || len(z.File) != 2 {
		t.Fatalf("zip: %v", err)
	}
	f, _ := z.File[0].Open()
	var m struct {
		Version string `json:"version"`
		Server  struct {
			EntryPoint string `json:"entry_point"`
		} `json:"server"`
	}
	if err := json.NewDecoder(f).Decode(&m); err != nil || m.Version != "1.2.3" || m.Server.EntryPoint != z.File[1].Name {
		t.Fatalf("manifest: %+v %v", m, err)
	}
	if z.File[1].Mode().Perm()&0o100 == 0 {
		t.Fatal("the program in the extension is not executable")
	}
}
