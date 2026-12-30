package provision

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"capypbx/internal/events"
	"capypbx/internal/phonebook"
	"capypbx/internal/secret"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

// Setting keys in the settings table.
const (
	keyToken      = "provision.token"
	keyPnP        = "provision.pnp"
	keyLANOnly    = "provision.lan_only"
	keySIPHost    = "provision.sip_host"
	keyTransport  = "provision.transport"
	keyTimeZone   = "provision.time_zone"
	keyTZName     = "provision.time_zone_name"
	keyNTP        = "provision.ntp_server"
	keyAdminPW    = "provision.admin_password"
	keyDialPrefix = "phonebook.dial_prefix"
	keyCountry    = "phonebook.country_code"
)

// Options are the settings an administrator can change.
type Options struct {
	PnP          bool   `json:"pnp" doc:"Answer the plug-and-play requests of new phones on the local network (SIP multicast)"`
	LANOnly      bool   `json:"lan_only" doc:"Hand out configuration files only to private networks and the allowlist"`
	SIPHost      string `json:"sip_host" maxLength:"253" doc:"Address the phones register to; empty = the address they downloaded the configuration from"`
	Transport    string `json:"transport" enum:"udp,tcp,tls"`
	TimeZone     string `json:"time_zone" example:"+1" doc:"Yealink time zone offset"`
	TimeZoneName string `json:"time_zone_name" example:"Germany(Berlin)" doc:"Yealink time zone name (controls daylight saving time)"`
	NTPServer    string `json:"ntp_server" example:"pool.ntp.org"`
	DialPrefix   string `json:"dial_prefix" maxLength:"8" example:"0" doc:"Outside line prefix put in front of external phonebook numbers"`
	CountryCode  string `json:"country_code" maxLength:"4" example:"49" doc:"Own country code, for matching caller numbers to phonebook entries"`
}

// Service hands out configuration files and keeps the provisioning settings.
type Service struct {
	st       *store.Store
	box      *secret.Box
	guard    *security.Guard
	bus      *events.Bus
	log      *slog.Logger
	dataDir  string
	httpPort int
	sipPort  int
	realm    string
}

// New creates the service. httpListen and sipListen are the listen addresses
// of the web server and of SIP (for the URLs and the SIP port in the files).
func New(st *store.Store, box *secret.Box, guard *security.Guard, bus *events.Bus, log *slog.Logger, dataDir, httpListen, sipListen, realm string) *Service {
	return &Service{st: st, box: box, guard: guard, bus: bus, log: log, dataDir: dataDir,
		httpPort: portOf(httpListen, 80), sipPort: portOf(sipListen, 5060), realm: realm}
}

func portOf(listen string, def int) int {
	_, p, err := net.SplitHostPort(listen)
	if err != nil {
		return def
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		return def
	}
	return n
}

func (s *Service) get(ctx context.Context, key, def string) string {
	v, err := s.st.GetSetting(ctx, key, def)
	if err != nil {
		return def
	}
	return v
}

// Token returns the secret path part of the provisioning URL (created on first use).
func (s *Service) Token(ctx context.Context) string {
	t := s.get(ctx, keyToken, "")
	if t == "" {
		t = strings.ToLower(secret.RandomPassword(16))
		_ = s.st.SetSetting(ctx, keyToken, t)
	}
	return t
}

// NewToken replaces the token. Phones that are already set up keep the old
// URL until they are set up again, so this is for emergencies.
func (s *Service) NewToken(ctx context.Context) error {
	return s.st.SetSetting(ctx, keyToken, strings.ToLower(secret.RandomPassword(16)))
}

// AdminPassword returns the web password the phones get (created on first use).
func (s *Service) AdminPassword(ctx context.Context) string {
	enc := s.get(ctx, keyAdminPW, "")
	if enc != "" {
		if pw, err := s.box.Open(enc); err == nil {
			return pw
		}
	}
	pw := secret.RandomPassword(12)
	if enc, err := s.box.Seal(pw); err == nil {
		_ = s.st.SetSetting(ctx, keyAdminPW, enc)
	}
	return pw
}

// Options returns the current settings.
func (s *Service) Options(ctx context.Context) Options {
	return Options{
		PnP:          s.get(ctx, keyPnP, "1") == "1",
		LANOnly:      s.get(ctx, keyLANOnly, "1") == "1",
		SIPHost:      s.get(ctx, keySIPHost, ""),
		Transport:    s.get(ctx, keyTransport, "udp"),
		TimeZone:     s.get(ctx, keyTimeZone, "+1"),
		TimeZoneName: s.get(ctx, keyTZName, "Germany(Berlin)"),
		NTPServer:    s.get(ctx, keyNTP, "pool.ntp.org"),
		DialPrefix:   s.get(ctx, keyDialPrefix, "0"),
		CountryCode:  s.get(ctx, keyCountry, "49"),
	}
}

// SetOptions stores the settings.
func (s *Service) SetOptions(ctx context.Context, o Options) error {
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	if o.Transport == "" {
		o.Transport = "udp"
	}
	for k, v := range map[string]string{keyPnP: b(o.PnP), keyLANOnly: b(o.LANOnly), keySIPHost: strings.TrimSpace(o.SIPHost), keyTransport: o.Transport,
		keyTimeZone: strings.TrimSpace(o.TimeZone), keyTZName: strings.TrimSpace(o.TimeZoneName), keyNTP: strings.TrimSpace(o.NTPServer),
		keyDialPrefix: strings.TrimSpace(o.DialPrefix), keyCountry: strings.TrimPrefix(strings.TrimSpace(o.CountryCode), "+")} {
		if err := s.st.SetSetting(ctx, k, v); err != nil {
			return err
		}
	}
	return nil
}

// PnPEnabled reports whether plug-and-play requests are answered.
func (s *Service) PnPEnabled(ctx context.Context) bool { return s.Options(ctx).PnP }

// URL returns the provisioning URL for a host (IP or name the phones reach the PBX at).
func (s *Service) URL(ctx context.Context, host string) string {
	hp := host
	if s.httpPort != 80 {
		hp = net.JoinHostPort(host, strconv.Itoa(s.httpPort))
	} else if strings.Contains(host, ":") {
		hp = "[" + host + "]"
	}
	return "http://" + hp + "/prov/" + s.Token(ctx) + "/"
}

// DialString turns a phonebook number into what a phone dials.
func (s *Service) DialString(ctx context.Context, number string) string {
	return phonebook.DialString(number, s.Options(ctx).DialPrefix)
}

// FirmwareDir is where firmware files are kept.
func (s *Service) FirmwareDir() string { return filepath.Join(s.dataDir, "firmware") }

func (s *Service) settings(ctx context.Context, host, model string) Settings {
	o := s.Options(ctx)
	sipHost := o.SIPHost
	if sipHost == "" {
		sipHost = host
	}
	sipPort := s.sipPort
	if o.Transport == "tls" {
		sipPort = 5061
	}
	base := s.URL(ctx, host)
	fw := ""
	if model != "" {
		if f, err := s.st.GetFirmware(ctx, model); err == nil {
			fw = base + "firmware/" + f.FileName
		}
	}
	return Settings{BaseURL: base, SIPHost: sipHost, SIPPort: sipPort, Transport: o.Transport, TimeZone: o.TimeZone, TimeZoneName: o.TimeZoneName,
		NTPServer: o.NTPServer, AdminPassword: s.AdminPassword(ctx), FirmwareURL: fw, RepeatMinutes: 1440,
		PhonebookName: "CapyPBX", Codes: s.codes(ctx)}
}

// codes returns the enabled feature codes (feature -> code).
func (s *Service) codes(ctx context.Context) map[string]string {
	codes, err := s.st.FeatureCodes(ctx)
	if err != nil {
		codes = append([]store.FeatureCode{}, store.DefaultFeatureCodes...)
		for i := range codes {
			codes[i].Enabled = true
		}
	}
	return store.FeatureCodeMap(codes)
}

// DeviceTemplate is the template key for the extra lines of a single phone.
func DeviceTemplate(mac string) string { return "mac:" + mac }

// Layers of extra configuration lines, in increasing precedence.
const (
	LayerAll      = "all"
	LayerModel    = "model"
	LayerTemplate = "template"
	LayerDevice   = "device"
)

// Draft replaces one layer of extra lines for a preview. For the template
// layer it can also carry the unsaved keys and names the template being
// edited (TemplateID 0 = a new template, previewed as the phone's own template).
type Draft struct {
	Layer      string         `json:"layer" enum:"all,model,template,device"`
	Extra      string         `json:"extra" maxLength:"65536"`
	TemplateID int64          `json:"template_id,omitempty" required:"false" doc:"Template being edited (layer template)"`
	Keys       []store.BLFKey `json:"keys,omitempty" required:"false" maxItems:"100" doc:"Unsaved keys of the template (layer template); null = the stored keys"`
}

// templates returns the named templates of a phone in increasing precedence:
// the template of its extension, then the template of the device. A
// template draft replaces the template it names.
func (s *Service) templates(ctx context.Context, dev *store.Device, ext *store.Extension, draft *Draft) []store.ConfigTemplate {
	var ids []int64
	if ext != nil && ext.TemplateID != nil {
		ids = append(ids, *ext.TemplateID)
	}
	if dev != nil && dev.TemplateID != nil && (len(ids) == 0 || ids[0] != *dev.TemplateID) {
		ids = append(ids, *dev.TemplateID)
	}
	var out []store.ConfigTemplate
	drafted := false
	for _, id := range ids {
		t, err := s.st.GetTemplate(ctx, id)
		if err != nil {
			continue
		}
		if draft != nil && draft.Layer == LayerTemplate && draft.TemplateID == id {
			t.Extra = draft.Extra
			if draft.Keys != nil {
				t.Keys = draft.Keys
			}
			drafted = true
		}
		out = append(out, t)
	}
	if draft != nil && draft.Layer == LayerTemplate && !drafted {
		// the template is not assigned to this phone (yet): preview it on top
		out = append(out, store.ConfigTemplate{ID: draft.TemplateID, Extra: draft.Extra, Keys: draft.Keys})
	}
	return out
}

// extras returns the extra lines in increasing precedence: all models,
// model, named templates, device. A draft replaces its layer.
func (s *Service) extras(ctx context.Context, model string, dev *store.Device, tpls []store.ConfigTemplate, draft *Draft) []string {
	layer := func(name, key string) string {
		if draft != nil && draft.Layer == name {
			return draft.Extra
		}
		x, _ := s.st.ProvisionExtra(ctx, key)
		return x
	}
	out := []string{layer(LayerAll, "*")}
	if model != "" {
		out = append(out, layer(LayerModel, model))
	}
	for _, t := range tpls {
		out = append(out, t.Extra)
	}
	if dev != nil && dev.MAC != "" {
		out = append(out, layer(LayerDevice, DeviceTemplate(dev.MAC)))
	}
	return out
}

// MergeKeys lays the key sets on top of each other, position by position;
// later sets win. Keys of type none stay in the result (they blank a key).
func MergeKeys(sets ...[]store.BLFKey) []store.BLFKey {
	byPos := map[int]store.BLFKey{}
	for _, set := range sets {
		for _, k := range set {
			byPos[k.Position] = k
		}
	}
	out := make([]store.BLFKey, 0, len(byPos))
	for _, k := range byPos {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

// ConfigFor builds the per-MAC file of a device as the phone would get it
// when reaching the PBX at host. draft (optional) replaces one layer of extra lines.
func (s *Service) ConfigFor(ctx context.Context, d store.Device, host string, draft ...Draft) (string, error) {
	var dr *Draft
	if len(draft) > 0 {
		dr = &draft[0]
	}
	set := s.settings(ctx, host, d.Model)
	m := ModelInfo(d.Model)
	var ext *store.Extension
	if d.ExtensionID != nil {
		e, err := s.st.GetExtension(ctx, *d.ExtensionID)
		if err != nil {
			return "", err
		}
		ext = &e
	}
	tpls := s.templates(ctx, &d, ext, dr)
	ex := s.extras(ctx, d.Model, &d, tpls, dr)
	if ext == nil || !ext.Enabled {
		return DeviceConfig(set, m, nil, ex...), nil
	}
	pw, err := s.box.Open(ext.SIPPasswordEnc)
	if err != nil {
		return "", err
	}
	own, err := s.st.ListBLFKeys(ctx, ext.ID)
	if err != nil {
		return "", err
	}
	var sets [][]store.BLFKey
	for _, t := range tpls {
		sets = append(sets, t.Keys)
	}
	keys := MergeKeys(append(sets, own)...)
	names := map[string]string{}
	if exts, err := s.st.ListExtensions(ctx); err == nil {
		for _, e := range exts {
			names[e.Number] = e.Name
		}
	}
	acc := &Account{Number: ext.Number, Name: ext.Name, Password: pw, Language: ext.Language, Codecs: ext.Codecs, Keys: keys, KeyNames: names, Realm: s.realm}
	return DeviceConfig(set, m, acc, ex...), nil
}

// --- HTTP ---

var (
	reMAC    = regexp.MustCompile(`^([0-9a-fA-F]{12})\.cfg$`)
	reCommon = regexp.MustCompile(`^y0{9,10}[0-9a-zA-Z]{2,3}\.cfg$`)
)

// allowed checks the source address when only the LAN may provision.
func (s *Service) allowed(ctx context.Context, ip string) bool {
	if !s.Options(ctx).LANOnly {
		return true
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || s.guard.Allowed(ip)
}

// ServeHTTP serves /prov/<token>/<file>.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ip := security.HostOnly(r.RemoteAddr)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.guard.IsBanned(ip) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !s.allowed(ctx, ip) {
		s.log.Warn("provisioning refused outside the lan", "ip", ip, "path", r.URL.Path)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/prov/")
	token, file, _ := strings.Cut(rest, "/")
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.Token(ctx))) != 1 {
		s.guard.Fail(ctx, security.ScopeWeb, ip, "wrong provisioning token")
		http.NotFound(w, r)
		return
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	ua := r.UserAgent()
	model, firmware, uaMAC := ParseUserAgent(ua)
	switch {
	case reCommon.MatchString(file):
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(Common(s.settings(ctx, host, model), s.extras(ctx, model, nil, nil, nil)...)))
	case reMAC.MatchString(file):
		mac := store.NormalizeMAC(reMAC.FindStringSubmatch(file)[1])
		if uaMAC != "" && uaMAC != mac {
			s.log.Warn("provisioning: mac in file name differs from the user agent", "file", file, "ua", ua, "ip", ip)
		}
		d, created, err := s.st.TouchProvisioning(ctx, mac, model, firmware, ua, ip)
		if err != nil {
			s.log.Error("provisioning: save device", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		body, err := s.ConfigFor(ctx, d, host)
		if err != nil {
			s.log.Error("provisioning: build config", "mac", mac, "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		s.log.Info("configuration downloaded", "mac", mac, "model", d.Model, "ip", ip, "assigned", d.ExtensionID != nil, "new", created)
		s.bus.Publish(events.DeviceChanged, map[string]any{"id": d.ID, "mac": d.MAC})
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(body))
	case file == "phonebook.xml":
		exts, err1 := s.st.ListExtensions(ctx)
		contacts, err2 := s.st.ListContacts(ctx, "", "")
		if err := errors.Join(err1, err2); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		prefix := s.Options(ctx).DialPrefix
		out, err := Phonebook(exts, contacts, func(n string) string { return phonebook.DialString(n, prefix) })
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		_, _ = w.Write(out)
	case strings.HasPrefix(file, "firmware/"):
		name := strings.TrimPrefix(file, "firmware/")
		if name != filepath.Base(name) || strings.HasPrefix(name, ".") || name == "" {
			http.NotFound(w, r)
			return
		}
		f, err := os.Open(filepath.Join(s.FirmwareDir(), name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, _ := f.Stat()
		s.log.Info("firmware downloaded", "file", name, "ip", ip)
		http.ServeContent(w, r, name, st.ModTime(), f)
	default:
		http.NotFound(w, r)
	}
}

// SaveFirmware stores an uploaded firmware file for a model.
func (s *Service) SaveFirmware(ctx context.Context, model, fileName string, data []byte) (store.Firmware, error) {
	name := filepath.Base(strings.ReplaceAll(fileName, "\\", "/"))
	if name == "." || name == "/" || name == "" || strings.HasPrefix(name, ".") {
		name = model + ".rom"
	}
	name = model + "-" + name
	if err := os.MkdirAll(s.FirmwareDir(), 0o755); err != nil {
		return store.Firmware{}, err
	}
	if old, err := s.st.GetFirmware(ctx, model); err == nil && old.FileName != name {
		_ = os.Remove(filepath.Join(s.FirmwareDir(), old.FileName))
	}
	if err := os.WriteFile(filepath.Join(s.FirmwareDir(), name), data, 0o644); err != nil {
		return store.Firmware{}, err
	}
	f := store.Firmware{Model: model, FileName: name, Version: versionFromName(name), Size: int64(len(data)), UpdatedAt: time.Now().UTC()}
	return f, s.st.SetFirmware(ctx, f)
}

// DeleteFirmware removes the firmware of a model.
func (s *Service) DeleteFirmware(ctx context.Context, model string) error {
	f, err := s.st.GetFirmware(ctx, model)
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.FirmwareDir(), f.FileName))
	return s.st.DeleteFirmware(ctx, model)
}

var reVersion = regexp.MustCompile(`\d+\.\d+\.\d+\.\d+`)

func versionFromName(name string) string { return reVersion.FindString(name) }

// Describe returns a short description for logs.
func (s *Service) Describe(ctx context.Context, host string) string {
	return fmt.Sprintf("provisioning url %s", s.URL(ctx, host))
}

// CountryCode returns the country code used to normalize phonebook numbers.
func (s *Service) CountryCode(ctx context.Context) string { return s.Options(ctx).CountryCode }
