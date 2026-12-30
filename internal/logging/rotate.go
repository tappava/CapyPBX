package logging

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// RotatingFile writes to <dir>/<name>.log and rotates daily at midnight
// (local time). The old file is compressed to <name>-YYYY-MM-DD.log.gz,
// files older than RetentionDays are deleted.
type RotatingFile struct {
	dir           string
	name          string
	retentionDays atomic.Int64
	now           func() time.Time

	mu      sync.Mutex
	f       *os.File
	day     string // day the open file belongs to (YYYY-MM-DD)
	wg      sync.WaitGroup
	onError func(error)
}

// NewRotatingFile opens or creates the current log file.
func NewRotatingFile(dir, name string, retentionDays int) (*RotatingFile, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	r := &RotatingFile{dir: dir, name: name, now: time.Now,
		onError: func(err error) { fmt.Fprintln(os.Stderr, "log rotation:", err) }}
	r.retentionDays.Store(int64(retentionDays))
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *RotatingFile) current() string { return filepath.Join(r.dir, r.name+".log") }

func (r *RotatingFile) open() error {
	path := r.current()
	// If an existing file belongs to an earlier day (the PBX was off over
	// midnight), it is rotated first.
	if st, err := os.Stat(path); err == nil {
		fileDay := st.ModTime().Format(time.DateOnly)
		if fileDay != r.now().Format(time.DateOnly) && st.Size() > 0 {
			r.rotateFile(path, fileDay)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return err
	}
	r.f = f
	r.day = r.now().Format(time.DateOnly)
	return nil
}

// Write implements io.Writer and rotates when the day changes.
func (r *RotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if today := r.now().Format(time.DateOnly); today != r.day {
		r.f.Close()
		r.rotateFile(r.current(), r.day)
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	return r.f.Write(p)
}

// rotateFile renames path and compresses it in the background.
func (r *RotatingFile) rotateFile(path, day string) {
	target := filepath.Join(r.dir, fmt.Sprintf("%s-%s.log", r.name, day))
	// If a file for that day already exists, append a counter.
	for i := 1; fileExists(target) || fileExists(target+".gz"); i++ {
		target = filepath.Join(r.dir, fmt.Sprintf("%s-%s.%d.log", r.name, day, i))
	}
	if err := os.Rename(path, target); err != nil {
		r.onError(err)
		return
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		if err := gzipFile(target); err != nil {
			r.onError(err)
		}
		r.cleanup()
	}()
}

// SetRetention changes the number of days rotated files are kept and cleans up.
func (r *RotatingFile) SetRetention(days int) {
	r.retentionDays.Store(int64(days))
	go r.cleanup()
}

func (r *RotatingFile) cleanup() {
	days := int(r.retentionDays.Load())
	if days <= 0 {
		return
	}
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return
	}
	cutoff := r.now().AddDate(0, 0, -days).Format(time.DateOnly)
	prefix := r.name + "-"
	var old []string
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, prefix) || !strings.HasSuffix(n, ".gz") {
			continue
		}
		day := strings.TrimPrefix(n, prefix)
		if len(day) < 10 {
			continue
		}
		if day[:10] < cutoff {
			old = append(old, n)
		}
	}
	sort.Strings(old)
	for _, n := range old {
		_ = os.Remove(filepath.Join(r.dir, n))
	}
}

// Close closes the file and waits for running compressions.
func (r *RotatingFile) Close() error {
	r.mu.Lock()
	err := r.f.Close()
	r.mu.Unlock()
	r.wg.Wait()
	return err
}

func gzipFile(path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(path+".gz", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		in.Close()
		return err
	}
	zw := gzip.NewWriter(out)
	_, err = io.Copy(zw, in)
	in.Close()
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
