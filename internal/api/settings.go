package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/auth"
	"capypbx/internal/config"
	"capypbx/internal/logging"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

// --- users ---

// UserOut is a login of the web UI.
type UserOut struct {
	ID          int64      `json:"id"`
	Username    string     `json:"username" example:"anna"`
	DisplayName string     `json:"display_name" example:"Anna Smith"`
	Role        string     `json:"role" enum:"admin,operator,viewer" doc:"admin = everything, operator = see everything and control calls, viewer = see everything"`
	Language    string     `json:"language" example:"de"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func userOut(u store.User) UserOut {
	return UserOut{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, Language: u.Language, LastLoginAt: u.LastLoginAt, CreatedAt: u.CreatedAt}
}

type UserFields struct {
	Username    string `json:"username,omitempty" pattern:"^[A-Za-z0-9._@-]{2,64}$" doc:"Required on create, cannot be changed"`
	DisplayName string `json:"display_name,omitempty" maxLength:"100"`
	Role        string `json:"role" enum:"admin,operator,viewer"`
	Language    string `json:"language,omitempty" example:"de"`
	Password    string `json:"password,omitempty" minLength:"10" maxLength:"200" doc:"Required on create; on update a new password (the user's sessions end)"`
}

// --- system settings (configuration file) ---

// SystemSettings are the startup settings; changes take effect after a restart.
type SystemSettings struct {
	HTTPListen      string `json:"http_listen" example:":8080" doc:"Address and port of the web UI and API"`
	SIPListen       string `json:"sip_listen" example:":5060" doc:"SIP over UDP and TCP"`
	SIPTLSListen    string `json:"sip_tls_listen" example:":5061" doc:"SIP over TLS, empty = off"`
	ExternalIP      string `json:"external_ip" doc:"Public address for phones and providers outside the network, empty = automatic"`
	RTPPortMin      int    `json:"rtp_port_min" minimum:"1024" maximum:"65534" example:"10000"`
	RTPPortMax      int    `json:"rtp_port_max" minimum:"1025" maximum:"65535" example:"10999"`
	DefaultLanguage string `json:"default_language" example:"de" doc:"Language of the login page and new users"`
	LogRetention    int    `json:"log_retention_days" minimum:"1" maximum:"3650" doc:"Keep rotated log files this many days (applies right away)"`
	LogConsole      bool   `json:"log_console" doc:"Also log to the console window"`
}

type SystemOut struct {
	Body struct {
		SystemSettings
		RestartRequired bool `json:"restart_required" doc:"Saved settings differ from the running ones"`
	}
}

var listenRE = regexp.MustCompile(`^(\[[0-9a-fA-F:.]+\]|[0-9.]*|[A-Za-z0-9.-]*):[0-9]{1,5}$`)

func settingsOf(c config.Config) SystemSettings {
	return SystemSettings{HTTPListen: c.HTTP.Listen, SIPListen: c.SIP.Listen, SIPTLSListen: c.SIP.TLSListen, ExternalIP: c.SIP.ExternalIP,
		RTPPortMin: c.RTP.PortMin, RTPPortMax: c.RTP.PortMax, DefaultLanguage: c.DefaultLanguage, LogRetention: c.Log.RetentionDays, LogConsole: c.Log.Console}
}

// --- certificate ---

// CertInfo describes the SIP TLS certificate.
type CertInfo struct {
	Subject    string    `json:"subject"`
	Issuer     string    `json:"issuer"`
	DNSNames   []string  `json:"dns_names"`
	IPs        []string  `json:"ips"`
	NotBefore  time.Time `json:"not_before"`
	NotAfter   time.Time `json:"not_after"`
	SelfSigned bool      `json:"self_signed"`
	Custom     bool      `json:"custom" doc:"Uploaded certificate (not the generated one)"`
}

type CertIn struct {
	Body struct {
		Certificate string `json:"certificate" minLength:"1" maxLength:"65536" doc:"PEM, the server certificate first, then intermediate certificates"`
		PrivateKey  string `json:"private_key" minLength:"1" maxLength:"65536" doc:"PEM private key matching the certificate"`
	}
}

func certPaths(c config.Config) (string, string, bool) {
	if c.SIP.TLSCert != "" && c.SIP.TLSKey != "" {
		return c.SIP.TLSCert, c.SIP.TLSKey, true
	}
	return filepath.Join(c.DataDir, "sip-tls.crt"), filepath.Join(c.DataDir, "sip-tls.key"), false
}

func certInfo(pemData []byte) (CertInfo, error) {
	b, _ := pem.Decode(pemData)
	if b == nil {
		return CertInfo{}, errors.New("no certificate")
	}
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return CertInfo{}, err
	}
	out := CertInfo{Subject: c.Subject.String(), Issuer: c.Issuer.String(), DNSNames: c.DNSNames, IPs: []string{}, NotBefore: c.NotBefore, NotAfter: c.NotAfter,
		SelfSigned: bytes.Equal(c.RawIssuer, c.RawSubject)}
	if out.DNSNames == nil {
		out.DNSNames = []string{}
	}
	for _, ip := range c.IPAddresses {
		out.IPs = append(out.IPs, ip.String())
	}
	return out, nil
}

// --- logs ---

type LogQuery struct {
	After int64  `query:"after" doc:"Only entries after this sequence number (for live updates)"`
	Level string `query:"level" enum:"debug,info,warn,error," doc:"Lowest level"`
	Area  string `query:"area"`
	Q     string `query:"q" doc:"Search in message and fields"`
	Limit int    `query:"limit" minimum:"1" maximum:"5000" default:"500"`
}

// LogFile is a log file on disk.
type LogFile struct {
	Name     string    `json:"name" example:"capypbx-2026-12-08.log.gz"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

var logFileRE = regexp.MustCompile(`^capypbx(-\d{4}-\d{2}-\d{2}(\.\d+)?)?\.log(\.gz)?$`)

func (a *API) loadConfig(ctx context.Context) (config.Config, error) {
	c, err := config.Load(a.DataDir)
	if err != nil {
		return c, a.errorf(ctx, http.StatusInternalServerError, "api.error.config_invalid", "error", err.Error())
	}
	return c, nil
}

func (a *API) registerSettings() {
	// users
	huma.Register(a.huma, op(http.MethodGet, "/users", "list-users", "Logins of the web UI", "Users", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []UserOut }, error) {
			l, err := a.Store.ListUsers(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			out := []UserOut{}
			for _, u := range l {
				out = append(out, userOut(u))
			}
			return &struct{ Body []UserOut }{Body: out}, nil
		})

	checkLang := func(ctx context.Context, l *string) error {
		if *l == "" {
			*l = a.DefaultLang
		}
		if !a.I18n.Has(*l) {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.unknown_language", "language", *l)
		}
		return nil
	}
	huma.Register(a.huma, op(http.MethodPost, "/users", "create-user", "Create a login", "Users", "admin"),
		func(ctx context.Context, in *struct{ Body UserFields }) (*struct{ Body UserOut }, error) {
			f := in.Body
			if f.Username == "" || f.Password == "" {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.user_fields")
			}
			if err := checkLang(ctx, &f.Language); err != nil {
				return nil, err
			}
			h, err := auth.HashPassword(f.Password)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			u := store.User{Username: f.Username, DisplayName: strings.TrimSpace(f.DisplayName), PasswordHash: h, Language: f.Language, Role: f.Role}
			if err := a.Store.CreateUser(ctx, &u); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "create", "user", u.Username, u.Role)
			return &struct{ Body UserOut }{Body: userOut(u)}, nil
		})

	admins := func(ctx context.Context) int {
		l, _ := a.Store.ListUsers(ctx)
		n := 0
		for _, u := range l {
			if u.Role == auth.RoleAdmin {
				n++
			}
		}
		return n
	}
	huma.Register(a.huma, op(http.MethodPut, "/users/{id}", "update-user", "Change a login", "Users", "admin"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id" minimum:"1"`
			Body UserFields
		}) (*struct{ Body UserOut }, error) {
			u, err := a.Store.GetUser(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.user_not_found")
			}
			f := in.Body
			if err := checkLang(ctx, &f.Language); err != nil {
				return nil, err
			}
			if u.Role == auth.RoleAdmin && f.Role != auth.RoleAdmin && admins(ctx) <= 1 {
				return nil, a.errorf(ctx, http.StatusConflict, "api.error.last_admin")
			}
			roleChanged := u.Role != f.Role
			u.DisplayName, u.Role, u.Language = strings.TrimSpace(f.DisplayName), f.Role, f.Language
			if err := a.Store.UpdateUser(ctx, u); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.user_not_found")
			}
			details := "role=" + u.Role
			if f.Password != "" {
				h, err := auth.HashPassword(f.Password)
				if err != nil {
					return nil, a.storeErr(ctx, err, "")
				}
				if err := a.Store.SetUserPassword(ctx, u.ID, h); err != nil {
					return nil, a.storeErr(ctx, err, "")
				}
				details += ",password"
			}
			// sessions keep their scopes until they are checked again, which happens per request;
			// a new password ends all other sessions of the user.
			if f.Password != "" || roleChanged {
				if p := auth.FromContext(ctx); p == nil || p.ID != u.ID || p.Kind != "user" {
					_ = a.Store.DeleteSessionsOf(ctx, u.ID)
				}
			}
			a.audit(ctx, "update", "user", u.Username, details)
			return &struct{ Body UserOut }{Body: userOut(u)}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/users/{id}", "delete-user", "Delete a login", "Users", "admin"),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			u, err := a.Store.GetUser(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.user_not_found")
			}
			if p := auth.FromContext(ctx); p != nil && p.Kind == "user" && p.ID == u.ID {
				return nil, a.errorf(ctx, http.StatusConflict, "api.error.delete_self")
			}
			if u.Role == auth.RoleAdmin && admins(ctx) <= 1 {
				return nil, a.errorf(ctx, http.StatusConflict, "api.error.last_admin")
			}
			if err := a.Store.DeleteUser(ctx, u.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.user_not_found")
			}
			a.audit(ctx, "delete", "user", u.Username, "")
			return nil, nil
		})

	// system settings
	sysOut := func(saved config.Config) *SystemOut {
		out := &SystemOut{}
		out.Body.SystemSettings = settingsOf(saved)
		run := settingsOf(a.Config)
		run.LogRetention, run.LogConsole = out.Body.LogRetention, out.Body.LogConsole
		out.Body.RestartRequired = run != out.Body.SystemSettings
		return out
	}
	huma.Register(a.huma, op(http.MethodGet, "/settings/system", "get-system-settings", "Network, ports, language and log retention", "Settings", "admin"),
		func(ctx context.Context, _ *struct{}) (*SystemOut, error) {
			c, err := a.loadConfig(ctx)
			if err != nil {
				return nil, err
			}
			return sysOut(c), nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/settings/system", "set-system-settings", "Change the startup settings (most take effect after a restart)", "Settings", "admin"),
		func(ctx context.Context, in *struct{ Body SystemSettings }) (*SystemOut, error) {
			s := in.Body
			for _, l := range []string{s.HTTPListen, s.SIPListen} {
				if !listenRE.MatchString(l) {
					return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_listen", "value", l)
				}
			}
			if s.SIPTLSListen != "" && !listenRE.MatchString(s.SIPTLSListen) {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_listen", "value", s.SIPTLSListen)
			}
			if s.ExternalIP != "" && net.ParseIP(s.ExternalIP) == nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_ip", "value", s.ExternalIP)
			}
			if !a.I18n.Has(s.DefaultLanguage) {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.unknown_language", "language", s.DefaultLanguage)
			}
			c, err := a.loadConfig(ctx)
			if err != nil {
				return nil, err
			}
			c.HTTP.Listen, c.SIP.Listen, c.SIP.TLSListen, c.SIP.ExternalIP = s.HTTPListen, s.SIPListen, s.SIPTLSListen, s.ExternalIP
			c.RTP.PortMin, c.RTP.PortMax, c.DefaultLanguage = s.RTPPortMin, s.RTPPortMax, s.DefaultLanguage
			c.Log.RetentionDays, c.Log.Console = s.LogRetention, s.LogConsole
			if err := config.Save(c); err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.config_invalid", "error", err.Error())
			}
			a.Logging.SetRetention(s.LogRetention)
			a.audit(ctx, "update", "system_settings", "", "")
			return sysOut(c), nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/system/restart", "restart", "Restart the PBX (running calls are dropped)", "Settings", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			if a.Restart == nil {
				return nil, a.errorf(ctx, http.StatusNotImplemented, "api.error.restart_unavailable")
			}
			a.audit(ctx, "restart", "system", "", "")
			go func() { time.Sleep(300 * time.Millisecond); a.Restart() }()
			return nil, nil
		})

	// certificate
	huma.Register(a.huma, op(http.MethodGet, "/settings/certificate", "get-certificate", "SIP TLS certificate", "Settings", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body CertInfo }, error) {
			c, err := a.loadConfig(ctx)
			if err != nil {
				return nil, err
			}
			certFile, _, custom := certPaths(c)
			b, err := os.ReadFile(certFile)
			if err != nil {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.no_certificate")
			}
			info, err := certInfo(b)
			if err != nil {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.no_certificate")
			}
			info.Custom = custom
			return &struct{ Body CertInfo }{Body: info}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/settings/certificate", "set-certificate", "Install a certificate for SIP over TLS (takes effect after a restart)", "Settings", "admin"),
		func(ctx context.Context, in *CertIn) (*struct{ Body CertInfo }, error) {
			certPEM, keyPEM := []byte(strings.TrimSpace(in.Body.Certificate)+"\n"), []byte(strings.TrimSpace(in.Body.PrivateKey)+"\n")
			if _, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.certificate_invalid", "error", err.Error())
			}
			info, err := certInfo(certPEM)
			if err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.certificate_invalid", "error", err.Error())
			}
			c, err := a.loadConfig(ctx)
			if err != nil {
				return nil, err
			}
			certFile, keyFile := filepath.Join(c.DataDir, "sip-tls-custom.crt"), filepath.Join(c.DataDir, "sip-tls-custom.key")
			if err := os.WriteFile(certFile, certPEM, 0o644); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			c.SIP.TLSCert, c.SIP.TLSKey = certFile, keyFile
			if c.SIP.TLSListen == "" {
				c.SIP.TLSListen = ":5061"
			}
			if err := config.Save(c); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			info.Custom = true
			a.audit(ctx, "update", "certificate", info.Subject, info.NotAfter.Format(time.DateOnly))
			return &struct{ Body CertInfo }{Body: info}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/settings/certificate", "reset-certificate", "Go back to the generated self-signed certificate", "Settings", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			c, err := a.loadConfig(ctx)
			if err != nil {
				return nil, err
			}
			c.SIP.TLSCert, c.SIP.TLSKey = "", ""
			if err := config.Save(c); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "delete", "certificate", "", "")
			return nil, nil
		})

	// logs
	huma.Register(a.huma, op(http.MethodGet, "/logs", "list-logs", "Recent log entries (live view)", "Logging", "admin"),
		func(ctx context.Context, in *LogQuery) (*struct{ Body []logging.Entry }, error) {
			min, ok := logging.ParseLevel(in.Level)
			if !ok {
				min, _ = logging.ParseLevel("debug")
			}
			return &struct{ Body []logging.Entry }{Body: a.Logging.Ring.Query(in.After, min, in.Area, in.Q, in.Limit)}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/logs/areas", "list-log-areas", "Log areas", "Logging", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
			return &struct{ Body []string }{Body: logging.Areas}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/logs/files", "list-log-files", "Log files on disk (current and rotated)", "Logging", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []LogFile }, error) {
			out := []LogFile{}
			if dir := a.Logging.Dir(); dir != "" {
				entries, _ := os.ReadDir(dir)
				for _, e := range entries {
					if !logFileRE.MatchString(e.Name()) {
						continue
					}
					if fi, err := e.Info(); err == nil {
						out = append(out, LogFile{Name: e.Name(), Size: fi.Size(), Modified: fi.ModTime()})
					}
				}
			}
			sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
			return &struct{ Body []LogFile }{Body: out}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/logs/files/{name}", "download-log-file", "Download a log file", "Logging", "admin"),
		func(ctx context.Context, in *struct {
			Name string `path:"name"`
		}) (*struct {
			ContentType        string `header:"Content-Type"`
			ContentDisposition string `header:"Content-Disposition"`
			Body               []byte
		}, error) {
			if !logFileRE.MatchString(in.Name) || a.Logging.Dir() == "" {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.not_found")
			}
			b, err := os.ReadFile(filepath.Join(a.Logging.Dir(), in.Name))
			if err != nil {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.not_found")
			}
			ct := "text/plain; charset=utf-8"
			if strings.HasSuffix(in.Name, ".gz") {
				ct = "application/gzip"
			}
			return &struct {
				ContentType        string `header:"Content-Type"`
				ContentDisposition string `header:"Content-Disposition"`
				Body               []byte
			}{ContentType: ct, ContentDisposition: `attachment; filename="` + in.Name + `"`, Body: b}, nil
		})
}

// Dashboard is everything the start page shows at once.
type Dashboard struct {
	Version       string                `json:"version"`
	UptimeSeconds int64                 `json:"uptime_seconds"`
	Stats         store.DayStats        `json:"stats"`
	Registered    int                   `json:"registered" doc:"Extensions with at least one registered phone"`
	Calls         []sipcore.CallInfo    `json:"calls"`
	Trunks        []sipcore.TrunkStatus `json:"trunks"`
	Audit         []store.AuditEntry    `json:"audit" doc:"Most recent configuration changes"`
}

func (a *API) registerDashboard() {
	huma.Register(a.huma, op(http.MethodGet, "/dashboard", "get-dashboard", "Overview: numbers of today, active calls, trunks, recent changes", "System", "read"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body Dashboard }, error) {
			st, err := a.Store.Stats(ctx, startOfToday())
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			d := Dashboard{Version: a.Version, UptimeSeconds: int64(time.Since(startedAt).Seconds()), Stats: st, Calls: a.SIP.ActiveCalls(), Trunks: []sipcore.TrunkStatus{}}
			if d.Calls == nil {
				d.Calls = []sipcore.CallInfo{}
			}
			seen := map[string]bool{}
			for _, b := range a.SIP.Bindings("") {
				seen[b.Number] = true
			}
			d.Registered = len(seen)
			for _, t := range a.SIP.TrunkStatuses() {
				d.Trunks = append(d.Trunks, t)
			}
			sort.Slice(d.Trunks, func(i, j int) bool { return d.Trunks[i].Name < d.Trunks[j].Name })
			if p := auth.FromContext(ctx); p.Has(auth.ScopeAdmin) {
				d.Audit, _ = a.Store.ListAudit(ctx, 8)
			}
			if d.Audit == nil {
				d.Audit = []store.AuditEntry{}
			}
			return &struct{ Body Dashboard }{Body: d}, nil
		})
}
