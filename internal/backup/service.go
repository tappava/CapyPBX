package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"capypbx/internal/events"
	"capypbx/internal/secret"
	"capypbx/internal/store"
)

// Settings of the backup schedule.
type Settings struct {
	Enabled      bool      `json:"enabled" doc:"Make backups on schedule"`
	Time         string    `json:"time" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" example:"03:00" doc:"Local time of the daily backup"`
	WithFirmware bool      `json:"with_firmware" doc:"Include the phone firmware files (large)"`
	Retention    Retention `json:"retention"`
	Encrypted    bool      `json:"encrypted" readOnly:"true" doc:"A backup password is set"`
}

const (
	keySettings = "backup.settings"
	keyPassword = "backup.password"
	keyLastDay  = "backup.last_scheduled_day"
)

// DefaultDir is the local target used when no target is configured.
const DefaultDir = "backups"

// Service makes backups.
type Service struct {
	st      *store.Store
	box     *secret.Box
	bus     *events.Bus
	log     *slog.Logger
	dataDir string
	version string
	mu      sync.Mutex // one run at a time
}

// New creates the service.
func New(st *store.Store, box *secret.Box, bus *events.Bus, log *slog.Logger, dataDir, version string) *Service {
	return &Service{st: st, box: box, bus: bus, log: log, dataDir: dataDir, version: version}
}

// Settings returns the schedule.
func (s *Service) Settings(ctx context.Context) Settings {
	set := Settings{Enabled: true, Time: "03:00", Retention: Retention{Daily: 7, Weekly: 4, Monthly: 12}}
	if v, _ := s.st.GetSetting(ctx, keySettings, ""); v != "" {
		_ = json.Unmarshal([]byte(v), &set)
	}
	pw, _ := s.st.GetSetting(ctx, keyPassword, "")
	set.Encrypted = pw != ""
	return set
}

// SetSettings stores the schedule. password: nil = unchanged, "" = no encryption.
func (s *Service) SetSettings(ctx context.Context, set Settings, password *string) error {
	set.Encrypted = false
	b, _ := json.Marshal(set)
	if err := s.st.SetSetting(ctx, keySettings, string(b)); err != nil {
		return err
	}
	if password != nil {
		v := ""
		if *password != "" {
			sealed, err := s.box.Seal(*password)
			if err != nil {
				return err
			}
			v = sealed
		}
		return s.st.SetSetting(ctx, keyPassword, v)
	}
	return nil
}

func (s *Service) password(ctx context.Context) string {
	v, _ := s.st.GetSetting(ctx, keyPassword, "")
	if v == "" {
		return ""
	}
	pw, err := s.box.Open(v)
	if err != nil {
		s.log.Error("backup password cannot be opened", "err", err)
		return ""
	}
	return pw
}

// --- targets ---

// TargetInfo is a target as the API shows it (secrets blanked).
type TargetInfo struct {
	ID      int64        `json:"id"`
	Name    string       `json:"name"`
	Enabled bool         `json:"enabled"`
	Config  TargetConfig `json:"config"`
	Default bool         `json:"default,omitempty" doc:"The built-in folder used while no target is configured"`
}

// Secrets that are never sent back.
func blank(c TargetConfig) TargetConfig {
	if c.Password != "" {
		c.Password = "********"
	}
	if c.PrivateKey != "" {
		c.PrivateKey = "********"
	}
	if c.SecretKey != "" {
		c.SecretKey = "********"
	}
	return c
}

func (s *Service) open(t store.BackupTarget) (TargetConfig, error) {
	var c TargetConfig
	plain, err := s.box.Open(t.Config)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal([]byte(plain), &c)
	return c, err
}

func (s *Service) defaultTarget() TargetInfo {
	return TargetInfo{ID: 0, Name: "", Enabled: true, Default: true, Config: TargetConfig{Type: TypeLocal, Path: filepath.Join(s.dataDir, DefaultDir)}}
}

// Targets lists the targets; without any, the built-in folder.
func (s *Service) Targets(ctx context.Context) ([]TargetInfo, error) {
	list, err := s.st.ListBackupTargets(ctx)
	if err != nil {
		return nil, err
	}
	out := []TargetInfo{}
	for _, t := range list {
		c, err := s.open(t)
		if err != nil {
			s.log.Error("backup target cannot be opened", "id", t.ID, "err", err)
			continue
		}
		out = append(out, TargetInfo{ID: t.ID, Name: t.Name, Enabled: t.Enabled, Config: blank(c)})
	}
	if len(out) == 0 {
		out = append(out, s.defaultTarget())
	}
	return out, nil
}

// SaveTarget creates or updates a target. Secrets given as "********" keep their stored value.
func (s *Service) SaveTarget(ctx context.Context, id int64, name string, enabled bool, c TargetConfig) (int64, error) {
	if id != 0 {
		old, err := s.st.GetBackupTarget(ctx, id)
		if err != nil {
			return 0, err
		}
		oc, err := s.open(old)
		if err == nil {
			if c.Password == "********" {
				c.Password = oc.Password
			}
			if c.PrivateKey == "********" {
				c.PrivateKey = oc.PrivateKey
			}
			if c.SecretKey == "********" {
				c.SecretKey = oc.SecretKey
			}
			if c.Type == TypeSFTP && c.HostKey == "" && oc.Host == c.Host {
				c.HostKey = oc.HostKey
			}
		}
	}
	b, _ := json.Marshal(c)
	sealed, err := s.box.Seal(string(b))
	if err != nil {
		return 0, err
	}
	t := store.BackupTarget{ID: id, Name: name, Type: c.Type, Config: sealed, Enabled: enabled}
	err = s.st.SaveBackupTarget(ctx, &t)
	return t.ID, err
}

// connect opens a target by ID (0 = built-in folder) and stores a learned SFTP host key.
func (s *Service) connect(ctx context.Context, id int64) (Target, TargetInfo, error) {
	if id == 0 {
		d := s.defaultTarget()
		t, err := Connect(ctx, d.Config, nil)
		return t, d, err
	}
	bt, err := s.st.GetBackupTarget(ctx, id)
	if err != nil {
		return nil, TargetInfo{}, err
	}
	c, err := s.open(bt)
	if err != nil {
		return nil, TargetInfo{}, err
	}
	info := TargetInfo{ID: bt.ID, Name: bt.Name, Enabled: bt.Enabled, Config: blank(c)}
	t, err := Connect(ctx, c, func(fp string) {
		c.HostKey = fp
		s.log.Info("sftp host key learned", "target", bt.Name, "fingerprint", fp)
		_, _ = s.SaveTarget(context.WithoutCancel(ctx), bt.ID, bt.Name, bt.Enabled, c)
	})
	return t, info, err
}

// Test connects to a target and lists it.
func (s *Service) Test(ctx context.Context, id int64) (int, error) {
	t, _, err := s.connect(ctx, id)
	if err != nil {
		return 0, err
	}
	defer t.Close()
	l, err := t.List(ctx)
	return len(l), err
}

// Files lists the backups at a target, newest first.
func (s *Service) Files(ctx context.Context, id int64) ([]Object, error) {
	t, _, err := s.connect(ctx, id)
	if err != nil {
		return nil, err
	}
	defer t.Close()
	l, err := t.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range l {
		if bt, ok := TimeOf(l[i].Name); ok {
			l[i].Time = bt
		}
	}
	sortNewest(l)
	return l, nil
}

func sortNewest(l []Object) {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j].Time.After(l[j-1].Time); j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

// Fetch opens a backup file at a target. The caller closes it.
func (s *Service) Fetch(ctx context.Context, id int64, name string) (io.ReadCloser, error) {
	t, _, err := s.connect(ctx, id)
	if err != nil {
		return nil, err
	}
	r, err := t.Get(ctx, name)
	if err != nil {
		t.Close()
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{r, closers{r, t}}, nil
}

type closers []io.Closer

func (c closers) Close() error {
	for _, x := range c {
		x.Close()
	}
	return nil
}

// --- running ---

// ErrBusy means a backup is already running.
var ErrBusy = errors.New("a backup is already running")

// Run makes a backup and sends it to all enabled targets.
func (s *Service) Run(ctx context.Context, trigger string) (store.BackupRun, error) {
	if !s.mu.TryLock() {
		return store.BackupRun{}, ErrBusy
	}
	defer s.mu.Unlock()
	run, err := s.st.StartBackupRun(ctx, trigger)
	if err != nil {
		return run, err
	}
	s.publish(run)
	set := s.Settings(ctx)
	fail := func(err error) (store.BackupRun, error) {
		run.Status, run.Error = "failed", err.Error()
		_ = s.st.FinishBackupRun(context.WithoutCancel(ctx), &run)
		s.publish(run)
		s.log.Error("backup failed", "err", err)
		return run, err
	}

	// 1. archive into a temporary file
	tmpDir := filepath.Join(s.dataDir, ".backup-out")
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		return fail(err)
	}
	defer os.RemoveAll(tmpDir)
	now := time.Now()
	run.File = FileName(now)
	tmp := filepath.Join(tmpDir, run.File)
	f, err := os.Create(tmp)
	if err != nil {
		return fail(err)
	}
	var w io.Writer = f
	var enc io.WriteCloser
	if pw := s.password(ctx); pw != "" {
		enc, err = Encrypt(f, pw)
		if err != nil {
			f.Close()
			return fail(err)
		}
		w = enc
		run.Encrypted = true
	}
	_, err = Write(ctx, w, s.st.DB, s.dataDir, s.version, set.WithFirmware)
	if err == nil && enc != nil {
		err = enc.Close()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fail(err)
	}
	fi, _ := os.Stat(tmp)
	run.Size = fi.Size()

	// 2. upload to every enabled target and thin out
	targets, err := s.Targets(ctx)
	if err != nil {
		return fail(err)
	}
	var details []string
	ok, failed := 0, 0
	for _, ti := range targets {
		if !ti.Enabled {
			continue
		}
		label := ti.Name
		if ti.Default {
			label = DefaultDir
		}
		if err := s.upload(ctx, ti.ID, tmp, run.File, run.Size, set.Retention); err != nil {
			failed++
			details = append(details, fmt.Sprintf("%s: %v", label, err))
			s.log.Warn("backup upload failed", "target", label, "err", err)
			continue
		}
		ok++
		details = append(details, label+": ok")
	}
	run.Details = strings.Join(details, "\n")
	switch {
	case ok == 0:
		run.Status, run.Error = "failed", "no target reached"
	case failed > 0:
		run.Status = "partial"
	default:
		run.Status = "ok"
	}
	if err := s.st.FinishBackupRun(context.WithoutCancel(ctx), &run); err != nil {
		return run, err
	}
	s.publish(run)
	s.log.Info("backup finished", "file", run.File, "size", run.Size, "status", run.Status, "encrypted", run.Encrypted)
	if run.Status == "failed" {
		return run, errors.New(run.Error)
	}
	return run, nil
}

func (s *Service) upload(ctx context.Context, id int64, file, name string, size int64, ret Retention) error {
	t, _, err := s.connect(ctx, id)
	if err != nil {
		return err
	}
	defer t.Close()
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := t.Put(ctx, name, f, size); err != nil {
		return err
	}
	l, err := t.List(ctx)
	if err != nil {
		return nil // stored; thinning out is tried next time
	}
	for _, o := range ret.Expired(l, time.Now()) {
		if err := t.Delete(ctx, o.Name); err != nil {
			s.log.Warn("old backup not deleted", "file", o.Name, "err", err)
		} else {
			s.log.Info("old backup deleted", "file", o.Name)
		}
	}
	return nil
}

func (s *Service) publish(r store.BackupRun) {
	if s.bus != nil {
		s.bus.Publish(events.BackupChanged, r)
	}
}

// Start runs the schedule until ctx ends.
func (s *Service) Start(ctx context.Context) {
	_ = s.st.FailRunningBackups(ctx)
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				s.tick(ctx, now)
			}
		}
	}()
}

func (s *Service) tick(ctx context.Context, now time.Time) {
	set := s.Settings(ctx)
	if !set.Enabled || now.Format("15:04") < set.Time {
		return
	}
	day := now.Format(time.DateOnly)
	if last, _ := s.st.GetSetting(ctx, keyLastDay, ""); last == day {
		return
	}
	_ = s.st.SetSetting(ctx, keyLastDay, day)
	if _, err := s.Run(ctx, "schedule"); err != nil && !errors.Is(err, ErrBusy) {
		s.log.Error("scheduled backup failed", "err", err)
	}
}

// --- restore ---

// Preview reads the manifest of a backup file.
func Preview(r io.Reader, password string) (Manifest, bool, error) {
	pr, encrypted, err := Open(r, password)
	if err != nil {
		return Manifest{}, encrypted, err
	}
	m, err := ReadManifest(pr)
	return m, encrypted, err
}

// Stage unpacks a backup into the restore folder; it is applied on the next start.
func (s *Service) Stage(r io.Reader, password string) (Manifest, error) {
	pr, _, err := Open(r, password)
	if err != nil {
		return Manifest{}, err
	}
	dir := filepath.Join(s.dataDir, PendingDir)
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Manifest{}, err
	}
	m, err := Extract(pr, dir)
	if err != nil {
		os.RemoveAll(dir)
		return m, err
	}
	if _, err := os.Stat(filepath.Join(dir, dbName)); err != nil {
		os.RemoveAll(dir)
		return m, ErrNotBackup
	}
	s.log.Warn("restore staged, applied on the next start", "created_at", m.CreatedAt, "version", m.Version)
	return m, nil
}
