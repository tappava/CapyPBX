package logging

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Entry is one log line in the live view.
type Entry struct {
	Seq   int64             `json:"seq"`
	Time  time.Time         `json:"time"`
	Level string            `json:"level" enum:"debug,info,warn,error"`
	Area  string            `json:"area"`
	Msg   string            `json:"msg"`
	Attrs map[string]string `json:"attrs,omitempty"`
}

// Ring keeps the most recent log entries in memory for the live view.
type Ring struct {
	mu   sync.Mutex
	buf  []Entry
	next int
	full bool
	seq  int64
}

// NewRing creates a buffer for n entries.
func NewRing(n int) *Ring { return &Ring{buf: make([]Entry, n)} }

func (r *Ring) add(e Entry) {
	r.mu.Lock()
	r.seq++
	e.Seq = r.seq
	r.buf[r.next] = e
	r.next = (r.next + 1) % len(r.buf)
	if r.next == 0 {
		r.full = true
	}
	r.mu.Unlock()
}

// Query filters the buffer. after = only entries with a higher sequence,
// minLevel = lowest level, area and q (text search) are optional.
// The result is oldest first and holds at most limit entries (the newest).
func (r *Ring) Query(after int64, minLevel slog.Level, area, q string, limit int) []Entry {
	r.mu.Lock()
	var all []Entry
	if r.full {
		all = append(all, r.buf[r.next:]...)
	}
	all = append(all, r.buf[:r.next]...)
	r.mu.Unlock()
	q = strings.ToLower(strings.TrimSpace(q))
	out := []Entry{}
	for _, e := range all {
		if e.Seq <= after || (area != "" && e.Area != area) {
			continue
		}
		if lvl, _ := ParseLevel(e.Level); lvl < minLevel {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Msg), q) && !attrsContain(e.Attrs, q) {
			continue
		}
		out = append(out, e)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func attrsContain(m map[string]string, q string) bool {
	for k, v := range m {
		if strings.Contains(strings.ToLower(v), q) || strings.Contains(strings.ToLower(k), q) {
			return true
		}
	}
	return false
}

// ringHandler feeds a Ring.
type ringHandler struct {
	ring  *Ring
	attrs []slog.Attr
	group string
}

func (h *ringHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *ringHandler) Handle(_ context.Context, rec slog.Record) error {
	e := Entry{Time: rec.Time, Level: strings.ToLower(rec.Level.String()), Msg: rec.Message, Attrs: map[string]string{}}
	put := func(a slog.Attr) {
		if a.Key == "area" {
			e.Area = a.Value.String()
			return
		}
		k := a.Key
		if h.group != "" {
			k = h.group + "." + k
		}
		e.Attrs[k] = fmt.Sprint(a.Value.Resolve().Any())
	}
	for _, a := range h.attrs {
		put(a)
	}
	rec.Attrs(func(a slog.Attr) bool { put(a); return true })
	if len(e.Attrs) == 0 {
		e.Attrs = nil
	}
	h.ring.add(e)
	return nil
}

func (h *ringHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return &ringHandler{ring: h.ring, attrs: append(append([]slog.Attr{}, h.attrs...), a...), group: h.group}
}

func (h *ringHandler) WithGroup(name string) slog.Handler {
	g := name
	if h.group != "" {
		g = h.group + "." + name
	}
	return &ringHandler{ring: h.ring, attrs: h.attrs, group: g}
}
