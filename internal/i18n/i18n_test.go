package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLocalesComplete fails the build when a language file has different keys
// or placeholders than the German reference.
func TestLocalesComplete(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.Problems() {
		t.Error(p)
	}
	if !c.Has("en") {
		t.Error("english missing")
	}
}

// TestUIKeysExist checks that every key used in the web UI
// (data-i18n="..." and t('...')) exists in the reference language.
func TestUIKeysExist(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	ref := c.Messages(Reference)
	dir := filepath.Join("..", "web", "static")
	re := regexp.MustCompile(`(?:data-i18n(?:-placeholder|-title)?="|\bt\(\s*['"])([a-z0-9_.]+)["']`)
	err = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if !strings.HasSuffix(p, ".html") && !strings.HasSuffix(p, ".js") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if strings.HasSuffix(m[1], ".") {
				// Dynamic key like t('status.' + st): there must be entries with that prefix.
				found := false
				for k := range ref {
					found = found || strings.HasPrefix(k, m[1])
				}
				if !found {
					t.Errorf("%s: no keys with prefix %q", filepath.Base(p), m[1])
				}
				continue
			}
			if _, ok := ref[m[1]]; !ok {
				t.Errorf("%s: key %q missing in %s.json", filepath.Base(p), m[1], Reference)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTranslate(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := c.T("de", "test.hello", "name", "Rufus"); got != "Hallo Rufus" {
		t.Errorf("got %q", got)
	}
	if got := c.T("en", "test.hello", "name", "Rufus"); got != "Hello Rufus" {
		t.Errorf("got %q", got)
	}
	if got := c.T("de-AT", "test.hello", "name", "Rufus"); got != "Hallo Rufus" {
		t.Errorf("regional variant: got %q", got)
	}
	if got := c.T("xx", "test.hello", "name", "Rufus"); got != "Hello Rufus" {
		t.Errorf("fallback: got %q", got)
	}
	if got := c.T("de", "does.not.exist"); got != "does.not.exist" {
		t.Errorf("unknown key: got %q", got)
	}
	if got := c.FromAcceptLanguage("ja-JP, de;q=0.8, en;q=0.5", "en"); got != "de" {
		t.Errorf("accept-language: got %q", got)
	}
}
