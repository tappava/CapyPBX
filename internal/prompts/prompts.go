package prompts

import (
	"embed"
	"strconv"
	"sync"

	"capypbx/internal/media"
)

//go:embed data
var data embed.FS

var (
	mu    sync.Mutex
	cache = map[string]media.Audio{}
)

// Lang returns a supported language (fallback German).
func Lang(l string) string {
	if l == "en" {
		return "en"
	}
	return "de"
}

// System returns a built-in prompt (nil if it does not exist).
func System(lang, key string) media.Audio {
	lang = Lang(lang)
	k := lang + "/" + key
	mu.Lock()
	defer mu.Unlock()
	if a, ok := cache[k]; ok {
		return a
	}
	raw, err := data.ReadFile("data/" + k + ".g722")
	if err != nil {
		return nil
	}
	c := media.NewCodec("g722", 9)
	a := media.Audio(c.Decode(raw))
	cache[k] = a
	return a
}

// Number returns a number as a prompt (numbers above MaxNumber digit by digit).
func Number(lang string, n int) media.Audio {
	if n >= 0 && n <= MaxNumber {
		return System(lang, "num_"+strconv.Itoa(n))
	}
	var out media.Audio
	for _, d := range strconv.Itoa(n) {
		out = append(out, System(lang, "num_"+string(d))...)
	}
	return out
}
