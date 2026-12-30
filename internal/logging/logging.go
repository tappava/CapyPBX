// Package logging provides the PBX's log: structured
// logging with log/slog, configurable level per area (sip, http, rtp, ...),
// daily rotation and compression.
//
// Each area gets its logger with For("sip"). Levels can be changed
// at runtime without recreating loggers.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Areas of the PBX. More are added with the stages.
const (
	AreaCore     = "core"
	AreaHTTP     = "http"
	AreaAPI      = "api"
	AreaSIP      = "sip"
	AreaRTP      = "rtp"
	AreaSecurity = "security"
	AreaDB       = "db"
	AreaProv     = "provisioning"
	AreaBackup   = "backup"
)

// Areas lists all areas (for filters in the web UI).
var Areas = []string{AreaCore, AreaHTTP, AreaAPI, AreaSIP, AreaRTP, AreaSecurity, AreaDB, AreaProv, AreaBackup}

// Levels holds the level per area and is safe for concurrent use.
type Levels struct {
	mu     sync.RWMutex
	def    slog.Level
	byArea map[string]slog.Level
}

// NewLevels builds Levels from a map like {"default":"info","sip":"debug"}.
func NewLevels(m map[string]string) *Levels {
	l := &Levels{def: slog.LevelInfo, byArea: map[string]slog.Level{}}
	l.Set(m)
	return l
}

// Set applies new levels. Unknown values are ignored.
func (l *Levels) Set(m map[string]string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for area, s := range m {
		lvl, ok := ParseLevel(s)
		if !ok {
			continue
		}
		if area == "default" {
			l.def = lvl
		} else {
			l.byArea[area] = lvl
		}
	}
}

// For returns the level of an area.
func (l *Levels) For(area string) slog.Level {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if lvl, ok := l.byArea[area]; ok {
		return lvl
	}
	return l.def
}

// Snapshot returns all set levels as text.
func (l *Levels) Snapshot() map[string]string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := map[string]string{"default": strings.ToLower(l.def.String())}
	for a, lvl := range l.byArea {
		out[a] = strings.ToLower(lvl.String())
	}
	return out
}

// ParseLevel understands debug, info, warn/warning and error.
func ParseLevel(s string) (slog.Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug, true
	case "info":
		return slog.LevelInfo, true
	case "warn", "warning":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	}
	return 0, false
}

// areaHandler filters by the area's level.
type areaHandler struct {
	levels *Levels
	area   string
	inner  slog.Handler
}

func (h *areaHandler) Enabled(_ context.Context, lvl slog.Level) bool {
	return lvl >= h.levels.For(h.area)
}

func (h *areaHandler) Handle(ctx context.Context, r slog.Record) error {
	return h.inner.Handle(ctx, r)
}

func (h *areaHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &areaHandler{levels: h.levels, area: h.area, inner: h.inner.WithAttrs(attrs)}
}

func (h *areaHandler) WithGroup(name string) slog.Handler {
	return &areaHandler{levels: h.levels, area: h.area, inner: h.inner.WithGroup(name)}
}

// multiHandler writes to several targets.
type multiHandler []slog.Handler

func (m multiHandler) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range m {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (m multiHandler) Handle(ctx context.Context, r slog.Record) error {
	var first error
	for _, h := range m {
		if err := h.Handle(ctx, r.Clone()); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (m multiHandler) WithAttrs(a []slog.Attr) slog.Handler {
	out := make(multiHandler, len(m))
	for i, h := range m {
		out[i] = h.WithAttrs(a)
	}
	return out
}

func (m multiHandler) WithGroup(n string) slog.Handler {
	out := make(multiHandler, len(m))
	for i, h := range m {
		out[i] = h.WithGroup(n)
	}
	return out
}

// Logging bundles targets and levels.
type Logging struct {
	Levels *Levels
	// Ring holds the most recent entries for the live view.
	Ring *Ring
	base slog.Handler
	file *RotatingFile
	dir  string
}

// Options control targets and retention.
type Options struct {
	Dir           string
	Levels        map[string]string
	RetentionDays int
	Console       bool
	// Extra is written to as well (e.g. for tests or the live view).
	Extra io.Writer
}

// New sets up logging. The file goes to <Dir>/capypbx.log.
func New(o Options) (*Logging, error) {
	var handlers multiHandler
	// The areaHandler does the level filtering; the targets accept everything from debug up.
	hopts := &slog.HandlerOptions{Level: slog.LevelDebug}
	var rf *RotatingFile
	if o.Dir != "" {
		var err error
		rf, err = NewRotatingFile(filepath.Clean(o.Dir), "capypbx", o.RetentionDays)
		if err != nil {
			return nil, err
		}
		handlers = append(handlers, slog.NewJSONHandler(rf, hopts))
	}
	if o.Console {
		handlers = append(handlers, slog.NewTextHandler(os.Stdout, hopts))
	}
	if o.Extra != nil {
		handlers = append(handlers, slog.NewJSONHandler(o.Extra, hopts))
	}
	ring := NewRing(5000)
	handlers = append(handlers, &ringHandler{ring: ring})
	return &Logging{Levels: NewLevels(o.Levels), Ring: ring, base: handlers, file: rf, dir: o.Dir}, nil
}

// For returns the logger of an area.
func (l *Logging) For(area string) *slog.Logger {
	return slog.New(&areaHandler{levels: l.Levels, area: area, inner: l.base.WithAttrs([]slog.Attr{slog.String("area", area)})})
}

// Dir is the log directory ("" = no files).
func (l *Logging) Dir() string { return l.dir }

// SetRetention changes how many days rotated files are kept.
func (l *Logging) SetRetention(days int) {
	if l.file != nil {
		l.file.SetRetention(days)
	}
}

// Close closes the log file.
func (l *Logging) Close() error {
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}
