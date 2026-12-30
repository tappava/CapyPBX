// Package i18n manages all of the PBX's texts.
//
// Each language is a flat JSON file in locales/ (e.g. de.json) that
// maps keys to texts. Placeholders are in curly braces:
// "Extension {number} created". German is the reference language: every
// other language must have exactly the same keys and placeholders, which
// the test TestLocalesComplete checks.
//
// The web UI uses the same files via GET /api/v1/i18n/{lang}.
// A new language is just a new file, without code changes.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

//go:embed locales/*.json
var localeFS embed.FS

// Reference is the language all others are checked against.
const Reference = "de"

// Fallback is used when a language or key is missing.
const Fallback = "en"

// Catalog holds all loaded languages.
type Catalog struct {
	langs map[string]map[string]string
	names map[string]string // language code -> name in its own language
}

// Load loads the built-in language files.
func Load() (*Catalog, error) { return LoadFS(localeFS, "locales") }

// LoadFS loads language files from any file system (for tests).
func LoadFS(fsys fs.FS, dir string) (*Catalog, error) {
	c := &Catalog{langs: map[string]map[string]string{}, names: map[string]string{}}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		code := strings.TrimSuffix(e.Name(), ".json")
		b, err := fs.ReadFile(fsys, dir+"/"+e.Name())
		if err != nil {
			return nil, err
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("language file %s: %w", e.Name(), err)
		}
		c.langs[code] = m
		c.names[code] = m["language.name"]
	}
	if _, ok := c.langs[Reference]; !ok {
		return nil, fmt.Errorf("reference language %q missing", Reference)
	}
	return c, nil
}

// Languages returns all available languages, sorted by code.
func (c *Catalog) Languages() []Language {
	out := make([]Language, 0, len(c.langs))
	for code := range c.langs {
		out = append(out, Language{Code: code, Name: c.names[code]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// Language describes a language for selection lists.
type Language struct {
	Code string `json:"code" doc:"Language code, e.g. de" example:"de"`
	Name string `json:"name" doc:"Name of the language in the language itself" example:"Deutsch"`
}

// Has reports whether a language is available.
func (c *Catalog) Has(lang string) bool {
	_, ok := c.langs[lang]
	return ok
}

// Messages returns all texts of a language. Missing keys are filled in from
// the fallback language.
func (c *Catalog) Messages(lang string) map[string]string {
	out := map[string]string{}
	for k, v := range c.langs[Fallback] {
		out[k] = v
	}
	for k, v := range c.langs[c.Resolve(lang)] {
		out[k] = v
	}
	return out
}

// Resolve picks the best available language, e.g. "de-AT" -> "de".
func (c *Catalog) Resolve(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if c.Has(lang) {
		return lang
	}
	if i := strings.IndexAny(lang, "-_"); i > 0 && c.Has(lang[:i]) {
		return lang[:i]
	}
	return Fallback
}

// FromAcceptLanguage picks a language from an Accept-Language header.
func (c *Catalog) FromAcceptLanguage(header, def string) string {
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		if tag == "" || tag == "*" {
			continue
		}
		tag = strings.ToLower(tag)
		if c.Has(tag) {
			return tag
		}
		if i := strings.IndexAny(tag, "-_"); i > 0 && c.Has(tag[:i]) {
			return tag[:i]
		}
	}
	return c.Resolve(def)
}

var placeholderRE = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)

// T translates key into lang and fills in placeholders: T("de", "x", "number", "101").
// If the key is missing everywhere, the key itself is returned.
func (c *Catalog) T(lang, key string, args ...any) string {
	msg, ok := c.langs[c.Resolve(lang)][key]
	if !ok {
		msg, ok = c.langs[Fallback][key]
	}
	if !ok {
		return key
	}
	if len(args) == 0 {
		return msg
	}
	vals := map[string]string{}
	for i := 0; i+1 < len(args); i += 2 {
		vals[fmt.Sprint(args[i])] = fmt.Sprint(args[i+1])
	}
	return placeholderRE.ReplaceAllStringFunc(msg, func(m string) string {
		if v, ok := vals[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// Placeholders returns the placeholders of a text, sorted.
func Placeholders(s string) []string {
	var out []string
	for _, m := range placeholderRE.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

// Problems checks all languages against the reference and returns a list of
// differences: missing or extra keys and differing placeholders.
func (c *Catalog) Problems() []string {
	ref := c.langs[Reference]
	var out []string
	for code, m := range c.langs {
		if code == Reference {
			continue
		}
		for k, v := range ref {
			other, ok := m[k]
			if !ok {
				out = append(out, fmt.Sprintf("%s: key %q missing", code, k))
				continue
			}
			if strings.Join(Placeholders(v), ",") != strings.Join(Placeholders(other), ",") {
				out = append(out, fmt.Sprintf("%s: platzhalter in %q weichen ab", code, k))
			}
		}
		for k := range m {
			if _, ok := ref[k]; !ok {
				out = append(out, fmt.Sprintf("%s: extra key %q", code, k))
			}
		}
	}
	sort.Strings(out)
	return out
}
