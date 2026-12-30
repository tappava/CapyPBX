// Package update checks whether a newer release of the PBX exists.
//
// Once a day the service asks the GitHub releases API for the latest
// release and compares its tag with the running version (SemVer). It only
// reads; downloading and installing stay with the administrator. The check
// can be turned off in the settings.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"capypbx/internal/store"
)

var errNoRelease = errors.New("no release published yet")

// ReleasesURL is the API address of the latest release (set by tests).
var ReleasesURL = "https://api.github.com/repos/tappava/CapyPBX/releases/latest"

const settingEnabled = "update.check"

// Status is what the UI shows.
type Status struct {
	Enabled   bool       `json:"enabled" doc:"Daily check is on"`
	Current   string     `json:"current" example:"1.0.0"`
	Latest    string     `json:"latest,omitempty" example:"1.1.0" doc:"Newest release, empty if unknown"`
	Available bool       `json:"available" doc:"A newer release exists"`
	URL       string     `json:"url,omitempty" doc:"Release page with the download"`
	Notes     string     `json:"notes,omitempty" doc:"Release notes (Markdown)"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
	NoRelease bool       `json:"no_release,omitempty" doc:"No release has been published yet"`
	Error     string     `json:"error,omitempty" doc:"Why the last check failed"`
}

// Service runs the check.
type Service struct {
	st      *store.Store
	log     *slog.Logger
	current string
	client  *http.Client

	mu     sync.Mutex
	status Status
}

func New(st *store.Store, log *slog.Logger, current string) *Service {
	return &Service{st: st, log: log, current: current, client: &http.Client{Timeout: 15 * time.Second},
		status: Status{Current: current}}
}

// Enabled reports whether the daily check is on (default: on).
func (s *Service) Enabled(ctx context.Context) bool {
	v, _ := s.st.GetSetting(ctx, settingEnabled, "1")
	return v != "0"
}

// SetEnabled turns the daily check on or off.
func (s *Service) SetEnabled(ctx context.Context, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.st.SetSetting(ctx, settingEnabled, v)
}

// Status returns the result of the last check.
func (s *Service) Status(ctx context.Context) Status {
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	st.Enabled = s.Enabled(ctx)
	return st
}

// Start checks shortly after start and then once a day until ctx ends.
func (s *Service) Start(ctx context.Context) {
	go func() {
		timer := time.NewTimer(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			if s.Enabled(ctx) {
				s.Check(ctx)
			}
			timer.Reset(24 * time.Hour)
		}
	}()
}

type release struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Check asks for the latest release now and returns the new status.
func (s *Service) Check(ctx context.Context) Status {
	now := time.Now().UTC()
	st := Status{Current: s.current, CheckedAt: &now}
	rel, err := s.fetch(ctx)
	switch {
	case errors.Is(err, errNoRelease):
		st.NoRelease = true
	case err != nil:
		st.Error = err.Error()
		s.log.Info("update check failed", "err", err)
	default:
		st.Latest = strings.TrimPrefix(rel.TagName, "v")
		st.URL = rel.HTMLURL
		st.Notes = rel.Body
		st.Available = Newer(st.Latest, s.current)
		if st.Available {
			s.log.Info("a newer version is available", "current", s.current, "latest", st.Latest)
		}
	}
	s.mu.Lock()
	s.status = st
	s.mu.Unlock()
	st.Enabled = s.Enabled(ctx)
	return st
}

func (s *Service) fetch(ctx context.Context) (release, error) {
	var rel release
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ReleasesURL, nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CapyPBX/"+s.current)
	res, err := s.client.Do(req)
	if err != nil {
		return rel, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return rel, errNoRelease
	case res.StatusCode != http.StatusOK:
		return rel, fmt.Errorf("release server answered %s", res.Status)
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&rel); err != nil {
		return rel, err
	}
	if rel.TagName == "" {
		return rel, fmt.Errorf("release without version")
	}
	return rel, nil
}

// Newer reports whether version a is newer than b (SemVer 2.0 precedence,
// build metadata ignored). Versions that cannot be parsed are never newer.
func Newer(a, b string) bool {
	va, ok1 := parse(a)
	vb, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	return compare(va, vb) > 0
}

type version struct {
	core [3]int
	pre  []string
}

func parse(s string) (version, bool) {
	var v version
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	core := s
	if i := strings.IndexByte(s, '-'); i >= 0 {
		core, v.pre = s[:i], strings.Split(s[i+1:], ".")
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.core[i] = n
	}
	return v, true
}

func compare(a, b version) int {
	for i := range a.core {
		if a.core[i] != b.core[i] {
			return sign(a.core[i] - b.core[i])
		}
	}
	// A pre-release is older than the release itself.
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		nx, errx := strconv.Atoi(x)
		ny, erry := strconv.Atoi(y)
		switch {
		case errx == nil && erry == nil:
			if nx != ny {
				return sign(nx - ny)
			}
		case errx == nil:
			return -1 // numeric identifiers sort before text
		case erry == nil:
			return 1
		default:
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
		}
	}
	return sign(len(a.pre) - len(b.pre))
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}
