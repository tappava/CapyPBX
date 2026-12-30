package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The committed file must list exactly the modules that are compiled in.
func TestLicenceFileIsCurrent(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "THIRD-PARTY-LICENSES.txt"))
	if err != nil {
		t.Fatal(err)
	}
	mods, err := modules()
	if err != nil {
		t.Skip("go list is not available:", err)
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	want := map[string]bool{}
	for _, m := range mods {
		want["  "+m.path+" "+m.version] = true
		if !strings.Contains(text, "\n"+m.path+" "+m.version+"\n===") {
			t.Errorf("%s %s is missing", m.path, m.version)
		}
	}
	list, _, _ := strings.Cut(text, "\nVoice prompts:")
	for _, l := range strings.Split(list, "\n") {
		if strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "  Go standard") && !want[l] {
			t.Errorf("%s is no longer used", strings.TrimSpace(l))
		}
	}
	if t.Failed() {
		t.Log("run: go run ./tools/licenses > THIRD-PARTY-LICENSES.txt")
	}
}
