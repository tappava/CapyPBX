package mcp

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const maxText = 200

var longNumberRE = regexp.MustCompile(`\+?\d[\d ()/.\-]{5,}\d`)

// clean prepares a result for an agent: texts are shortened and stripped of
// control characters, because callers choose their own display names, and
// outside numbers lose their last digits if the settings say so.
func clean(v any, mask bool) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	out := map[string]any{}
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	return walk(out, mask).(map[string]any), nil
}

func walk(v any, mask bool) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = walk(e, mask)
		}
	case []any:
		for i, e := range x {
			x[i] = walk(e, mask)
		}
	case string:
		return cleanText(x, mask)
	}
	return v
}

func cleanText(s string, mask bool) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText]) + "…"
	}
	if mask {
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			s = longNumberRE.ReplaceAllStringFunc(s, maskNumber)
		}
	}
	return s
}

// maskNumber hides the last four digits of a number with seven or more digits.
func maskNumber(n string) string {
	digits := 0
	for _, r := range n {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	if digits < 7 {
		return n
	}
	b := []byte(n)
	for i, hide := len(b)-1, 4; i >= 0 && hide > 0; i-- {
		if b[i] >= '0' && b[i] <= '9' {
			b[i] = 'x'
			hide--
		}
	}
	return string(b)
}
