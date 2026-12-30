// Package app wires up all the PBX's building blocks and starts them.
package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"capypbx/internal/api"
	"capypbx/internal/auth"
	"capypbx/internal/backup"
	"capypbx/internal/config"
	"capypbx/internal/events"
	"capypbx/internal/i18n"
	"capypbx/internal/logging"
	"capypbx/internal/mcp"
	"capypbx/internal/platform"
	"capypbx/internal/provision"
	"capypbx/internal/secret"
	"capypbx/internal/security"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
	"capypbx/internal/update"
	"capypbx/internal/web"
)

// Version is set at build time via -ldflags from the git tag. The value here
// is for a plain "go build"; raise it with every release.
var Version = "1.0.0"

// Options control startup.
type Options struct {
	DataDir     string
	Interactive bool // started by double click or in the console
}

// errRestart asks Run to start the PBX again in the same process.
var errRestart = errors.New("restart")

// Run starts the PBX and blocks until ctx ends. A restart requested through
// the API (new settings, restored backup) starts it again in the same process.
func Run(ctx context.Context, o Options) error {
	for {
		err := runOnce(ctx, o)
		if !errors.Is(err, errRestart) {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func runOnce(parent context.Context, o Options) error {
	// ctx ends with this run, so background work stops before a restart.
	ctx, cancelRun := context.WithCancel(parent)
	defer cancelRun()
	adopted, err := config.AdoptLegacyFiles(o.DataDir)
	if err != nil {
		return err
	}
	cfg, err := config.Load(o.DataDir)
	if err != nil {
		return err
	}
	logs, err := logging.New(logging.Options{
		Dir: filepath.Join(cfg.DataDir, "logs"), Levels: cfg.Log.Levels,
		RetentionDays: cfg.Log.RetentionDays, Console: cfg.Log.Console && o.Interactive,
	})
	if err != nil {
		return fmt.Errorf("logging: %w", err)
	}
	defer logs.Close()
	log := logs.For(logging.AreaCore)
	slog.SetDefault(log)
	log.Info("capypbx is starting", "version", Version, "data", cfg.DataDir)

	if adopted {
		log.Info("data of the previous product name taken over")
	}

	if done, err := backup.ApplyPending(cfg.DataDir); err != nil {
		log.Error("restoring the backup failed", "err", err)
	} else if done {
		log.Warn("backup restored")
		if c, err := config.Load(o.DataDir); err == nil {
			cfg = c // the configuration came with the backup
		}
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, config.DBName))
	if err != nil {
		return err
	}
	defer st.Close()

	box, err := secret.LoadOrCreate(cfg.DataDir)
	if err != nil {
		return err
	}
	cat, err := i18n.Load()
	if err != nil {
		return err
	}
	bus := events.New()
	guard, err := security.New(ctx, st, bus, logs.For(logging.AreaSecurity))
	if err != nil {
		return err
	}
	authSvc := auth.New(st)

	firstStart, err := ensureAdmin(ctx, st, cfg, log)
	if err != nil {
		return err
	}
	if err := syncRealm(ctx, st, box, cfg.SIP.Realm, log); err != nil {
		return err
	}

	// SIP
	var tlsConf *tls.Config
	if cfg.SIP.TLSListen != "" {
		tlsConf, err = loadOrCreateTLS(cfg)
		if err != nil {
			log.Error("sip tls disabled", "err", err)
		}
	}
	sipSrv, err := sipcore.New(cfg.SIP, cfg.RTP, st, bus, guard, logs.For(logging.AreaSIP))
	if err != nil {
		return err
	}
	sipSrv.SetPasswordOpener(box.Open)
	sipSrv.SetDefaultLanguage(cfg.DefaultLanguage)
	sipSrv.SetRecordingDir(filepath.Join(cfg.DataDir, "recordings"))
	updateSvc := update.New(st, logs.For(logging.AreaCore), Version)
	backupSvc := backup.New(st, box, bus, logs.For(logging.AreaBackup), cfg.DataDir, Version)
	provSvc := provision.New(st, box, guard, bus, logs.For(logging.AreaProv), cfg.DataDir, cfg.HTTP.Listen, cfg.SIP.Listen, cfg.SIP.Realm)
	sipSrv.SetProvisioner(provSvc)
	sipCtx, stopSIP := context.WithCancel(context.Background())
	defer stopSIP()
	if err := sipSrv.Start(sipCtx, tlsConf); err != nil {
		return err
	}

	// HTTP: API, docs and web UI
	restartCh := make(chan struct{}, 1)
	restart := func() {
		select {
		case restartCh <- struct{}{}:
		default:
		}
	}
	mux := http.NewServeMux()
	agents := mcp.New(st, authSvc, guard, bus, provSvc, logs.For(logging.AreaAPI), Version)
	agents.SetAPI(mux)
	mux.Handle(mcp.Path, agents)
	api.Mount(mux, api.Deps{
		MCP: agents, Store: st, Auth: authSvc, Guard: guard, Bus: bus, SIP: sipSrv, I18n: cat, Secret: box, Prov: provSvc, Backup: backupSvc, Update: updateSvc, Config: cfg, DataDir: cfg.DataDir, Restart: restart,
		Logging: logs, Log: logs.For(logging.AreaAPI), Realm: cfg.SIP.Realm, Version: Version, DefaultLang: cfg.DefaultLanguage,
	})
	mux.Handle("/prov/", provSvc)
	mux.Handle("/", web.Handler())
	httpLog := logs.For(logging.AreaHTTP)
	srv := &http.Server{
		Addr:              cfg.HTTP.Listen,
		Handler:           withHTTPLog(httpLog, guard, mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	ln, err := net.Listen("tcp", cfg.HTTP.Listen)
	if err != nil {
		return fmt.Errorf("web ui on %s: %w", cfg.HTTP.Listen, err)
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			httpLog.Error("http-server", "err", err)
		}
	}()
	url := "http://localhost" + portSuffix(cfg.HTTP.Listen)
	log.Info("web ui ready", "url", url, "api_docs", url+"/api/docs")

	if o.Interactive {
		fmt.Printf("\n  CapyPBX %s is running.\n  Web UI:   %s\n  API docs: %s/api/docs\n  Press Ctrl+C to quit.\n\n", Version, url, url)
		if firstStart {
			platform.OpenBrowser(url)
		}
	}

	go midnightMarker(ctx, log)
	backupSvc.Start(ctx)
	updateSvc.Start(ctx)
	go purgeSessions(ctx, st)
	go purgeRecordings(ctx, sipSrv)

	restarting := false
	select {
	case <-ctx.Done():
	case <-restartCh:
		restarting = true
	}
	log.Info("capypbx is shutting down", "restart", restarting)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	stopSIP()
	time.Sleep(300 * time.Millisecond) // let the BYEs go out
	if restarting {
		return errRestart
	}
	return nil
}

// ensureAdmin creates the "admin" login with a random password on first start.
// The password is shown in the console, the log and data/ADMIN-PASSWORD.txt.
func ensureAdmin(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) (bool, error) {
	n, err := st.CountUsers(ctx)
	if err != nil || n > 0 {
		return false, err
	}
	pw := secret.RandomPassword(14)
	h, err := auth.HashPassword(pw)
	if err != nil {
		return false, err
	}
	if err := st.CreateUser(ctx, &store.User{Username: "admin", DisplayName: "Administrator", PasswordHash: h, Language: cfg.DefaultLanguage, Role: "admin"}); err != nil {
		return false, err
	}
	path := filepath.Join(cfg.DataDir, "ADMIN-PASSWORD.txt")
	text := fmt.Sprintf("CapyPBX – first login\r\n\r\nUser: admin\r\nPassword: %s\r\n\r\nPlease change it after the first login and delete this file.\r\n", pw)
	_ = os.WriteFile(path, []byte(text), 0o600)
	log.Warn("first start: admin login created", "user", "admin", "password_file", path)
	fmt.Printf("\n  First start: login 'admin', password: %s\n  (also stored in %s)\n", pw, path)
	return true, nil
}

// syncRealm recomputes the HA1 values when the SIP realm has changed.
func syncRealm(ctx context.Context, st *store.Store, box *secret.Box, realm string, log *slog.Logger) error {
	old, err := st.GetSetting(ctx, "sip.realm", "")
	if err != nil || old == realm {
		return err
	}
	exts, err := st.ListExtensions(ctx)
	if err != nil {
		return err
	}
	for _, e := range exts {
		pw, err := box.Open(e.SIPPasswordEnc)
		if err != nil {
			log.Error("sip password not readable", "number", e.Number, "err", err)
			continue
		}
		e.SIPHA1 = sipcore.HA1(e.Number, realm, pw)
		if err := st.UpdateExtension(ctx, &e); err != nil {
			return err
		}
	}
	if old != "" {
		log.Info("sip realm changed, credentials recomputed", "old", old, "new", realm)
	}
	return st.SetSetting(ctx, "sip.realm", realm)
}

func portSuffix(listen string) string {
	_, p, err := net.SplitHostPort(listen)
	if err != nil || p == "80" {
		return ""
	}
	return ":" + p
}

// midnightMarker writes an entry shortly after midnight so that the
// log file rotates on time even without traffic.
func midnightMarker(ctx context.Context, log *slog.Logger) {
	for {
		now := time.Now()
		next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 1, 0, now.Location())
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
			log.Info("new day", "date", time.Now().Format(time.DateOnly))
		}
	}
}

func purgeSessions(ctx context.Context, st *store.Store) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = st.PurgeSessions(ctx)
		}
	}
}

// purgeRecordings deletes expired call recordings (at start and hourly).
func purgeRecordings(ctx context.Context, s *sipcore.Server) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		s.PurgeRecordings(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// statusRecorder remembers the HTTP status for the log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap allows WebSocket hijacking through the recorder.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func withHTTPLog(log *slog.Logger, guard *security.Guard, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if guard.IsBanned(r.RemoteAddr) {
			http.Error(w, "403 forbidden", http.StatusForbidden)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(rec, r)
		log.Debug("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds(), "ip", security.HostOnly(r.RemoteAddr))
	})
}

// OpenAPI returns the API description without starting the PBX.
func OpenAPI() ([]byte, error) {
	cat, err := i18n.Load()
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	api.Mount(mux, api.Deps{I18n: cat, Version: Version, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/openapi.json", nil))
	if rec.Code != http.StatusOK {
		return nil, fmt.Errorf("openapi: status %d", rec.Code)
	}
	return rec.Body.Bytes(), nil
}
