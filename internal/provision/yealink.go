// Package provision generates the configuration files that phones download
// on their own (auto provisioning). Yealink comes first: a phone asks for a
// common file (y0000000000xx.cfg) and for its own file (<mac>.cfg) and gets
// its account, codecs, line keys, phonebook and firmware from it.
package provision

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strings"

	"capypbx/internal/store"
)

// Model describes a phone model.
type Model struct {
	Name     string `json:"name" example:"T46U"`
	LineKeys int    `json:"line_keys" doc:"Number of programmable line keys"`
	Opus     bool   `json:"opus" doc:"Supports the Opus codec"`
}

// Models are the Yealink models with built-in templates.
var Models = []Model{
	{Name: "T31P", LineKeys: 2},
	{Name: "T46U", LineKeys: 27, Opus: true},
	{Name: "T54W", LineKeys: 27, Opus: true},
	{Name: "T57W", LineKeys: 29, Opus: true},
	{Name: "CP925", LineKeys: 0, Opus: true},
}

// ModelInfo returns the model (unknown models get 10 line keys).
func ModelInfo(name string) Model {
	for _, m := range Models {
		if strings.EqualFold(m.Name, name) {
			return m
		}
	}
	return Model{Name: name, LineKeys: 10}
}

// ParseUserAgent reads model, firmware and MAC from a Yealink HTTP user agent,
// e.g. "Yealink SIP-T46U 108.86.0.20 80:5e:c0:11:22:33".
func ParseUserAgent(ua string) (model, firmware, mac string) {
	f := strings.Fields(ua)
	if len(f) < 2 || !strings.EqualFold(f[0], "Yealink") {
		return "", "", ""
	}
	model = strings.TrimPrefix(strings.TrimPrefix(f[1], "SIP-"), "SIP")
	if len(f) > 2 {
		firmware = f[2]
	}
	if len(f) > 3 {
		mac = store.NormalizeMAC(f[3])
	}
	return model, firmware, mac
}

// Settings are the PBX-wide provisioning settings.
type Settings struct {
	BaseURL       string // http://host:port/prov/<token>/
	SIPHost       string
	SIPPort       int
	Transport     string // udp, tcp, tls
	TimeZone      string // e.g. "+1"
	TimeZoneName  string // e.g. "Germany(Berlin)"
	NTPServer     string
	AdminPassword string // web UI password of the phones (user admin)
	FirmwareURL   string // empty = no firmware update
	RepeatMinutes int
	PhonebookName string
	Codes         map[string]string // enabled feature codes, feature -> code (store.Feat...)
}

// Account is the extension a phone is assigned to.
type Account struct {
	Number      string
	Name        string
	Password    string
	Language    string // de, en
	Codecs      []string
	Keys        []store.BLFKey
	KeyNames    map[string]string // extension number -> name (labels for BLF keys)
	Realm       string
	SpeedPrefix string
}

var transportCodes = map[string]int{"udp": 0, "tcp": 1, "tls": 2}

// guiLanguage maps UI languages to Yealink's lang.gui names. Languages the
// phones do not offer are left out, so the phone keeps its own setting.
var guiLanguage = map[string]string{
	"de": "German", "en": "English", "es": "Spanish", "fr": "French", "it": "Italian",
	"pl": "Polish", "pt": "Portuguese", "tr": "Turkish",
}

// keyTypes are Yealink's line key (DSS key) type numbers.
var keyTypes = map[string]int{
	store.KeyNone: 0, store.KeyConference: 1, store.KeyForward: 2, store.KeyTransfer: 3, store.KeyHold: 4, store.KeyDND: 5,
	store.KeyVoicemail: 12, store.KeySpeedDial: 13, store.KeyLine: 15, store.KeyBLF: 16, store.KeyGroupPickup: 23,
	store.KeyHistory: 28, store.KeyDirectory: 61, store.KeyPark: 16,
}

type cfg struct {
	b strings.Builder
}

func (c *cfg) set(key string, v any) {
	s := fmt.Sprint(v)
	s = strings.NewReplacer("\r", "", "\n", " ").Replace(s)
	fmt.Fprintf(&c.b, "%s = %s\n", key, s)
}

func (c *cfg) comment(s string) { fmt.Fprintf(&c.b, "\n## %s\n", s) }

func (c *cfg) common(s Settings) {
	c.comment("provisioning")
	c.set("static.auto_provision.server.url", s.BaseURL)
	c.set("static.auto_provision.pnp_enable", 1)
	c.set("static.auto_provision.repeat.enable", 1)
	c.set("static.auto_provision.repeat.minutes", s.RepeatMinutes)
	c.set("static.auto_provision.power_on", 1)
	c.set("static.auto_provision.dhcp_option.enable", 1)
	if s.FirmwareURL != "" {
		c.set("static.firmware.url", s.FirmwareURL)
	}
	if s.AdminPassword != "" {
		c.set("static.security.user_password", "admin:"+s.AdminPassword)
	}
	c.comment("time")
	if s.TimeZone != "" {
		c.set("local_time.time_zone", s.TimeZone)
	}
	if s.TimeZoneName != "" {
		c.set("local_time.time_zone_name", s.TimeZoneName)
	}
	if s.NTPServer != "" {
		c.set("local_time.ntp_server1", s.NTPServer)
	}
	c.set("local_time.time_format", 1)
	c.set("local_time.date_format", 5)
	c.comment("features")
	c.set("sip.notify_reboot_enable", 1)
	c.set("features.pickup.direct_pickup_enable", 1)
	c.set("features.pickup.direct_pickup_code", s.Codes[store.FeatDirectedPickup])
	c.set("features.pickup.group_pickup_enable", 1)
	c.set("features.pickup.group_pickup_code", s.Codes[store.FeatGroupPickup])
	c.set("features.pickup.blf_visual_enable", 1)
	c.set("features.pickup.blf_audio_enable", 0)
	c.set("transfer.dsskey_deal_type", 2)
	c.set("features.dtmf.hide", 0)
	c.set("features.remote_phonebook.enable", 1)
	c.set("features.remote_phonebook.flash_time", 3600)
	c.set("remote_phonebook.data.1.url", s.BaseURL+"phonebook.xml")
	c.set("remote_phonebook.data.1.name", s.PhonebookName)
	c.set("remote_phonebook.display_name", s.PhonebookName)
}

// Common builds the common file (y0000000000xx.cfg): settings that are the
// same for every phone.
func Common(s Settings, extra ...string) string {
	var c cfg
	c.b.WriteString("#!version:1.0.0.1\n## CapyPBX – generated automatically, changes are overwritten\n")
	c.common(s)
	appendExtra(&c, extra)
	return merge(c.b.String())
}

// DeviceConfig builds the per-MAC file. acc == nil means the phone is not
// assigned yet: it gets the common settings and asks again soon.
func DeviceConfig(s Settings, m Model, acc *Account, extra ...string) string {
	var c cfg
	c.b.WriteString("#!version:1.0.0.1\n## CapyPBX – generated automatically, changes are overwritten\n")
	if acc == nil {
		s.RepeatMinutes = 2
		c.common(s)
		c.comment("not assigned to an extension yet")
		c.set("account.1.enable", 0)
		appendExtra(&c, extra)
		return merge(c.b.String())
	}
	c.common(s)
	if l, ok := guiLanguage[acc.Language]; ok {
		c.set("lang.gui", l)
		c.set("lang.wui", l)
	}
	c.comment("account")
	c.set("account.1.enable", 1)
	c.set("account.1.label", acc.Number)
	c.set("account.1.display_name", acc.Name)
	c.set("account.1.auth_name", acc.Number)
	c.set("account.1.user_name", acc.Number)
	c.set("account.1.password", acc.Password)
	c.set("account.1.sip_server.1.address", s.SIPHost)
	c.set("account.1.sip_server.1.port", s.SIPPort)
	c.set("account.1.sip_server.1.transport_type", transportCodes[s.Transport])
	c.set("account.1.sip_server.1.expires", 300)
	c.set("account.1.nat.udp_update_enable", 1)
	c.set("account.1.subscribe_mwi", 1)
	c.set("account.1.subscribe_mwi_expires", 3600)
	c.set("account.1.display_mwi.enable", 1)
	c.set("voice_mail.number.1", s.Codes[store.FeatVoicemail])
	c.set("account.1.blf.subscribe_period", 1800)
	c.set("account.1.dtmf.type", 1)
	c.comment("codecs")
	known := []string{"g722", "pcma", "pcmu", "opus"}
	prio := map[string]int{}
	for i, name := range acc.Codecs {
		prio[name] = i + 1
	}
	for _, name := range known {
		if name == "opus" && !m.Opus {
			continue
		}
		if p, ok := prio[name]; ok {
			c.set("account.1.codec."+name+".enable", 1)
			c.set("account.1.codec."+name+".priority", p)
		} else {
			c.set("account.1.codec."+name+".enable", 0)
		}
	}
	if m.LineKeys > 0 {
		c.comment("line keys")
		byPos := map[int]store.BLFKey{}
		for _, k := range acc.Keys {
			byPos[k.Position] = k
		}
		if _, ok := byPos[1]; !ok {
			byPos[1] = store.BLFKey{Position: 1, Type: store.KeyLine, Label: acc.Number}
		}
		for i := 1; i <= m.LineKeys; i++ {
			p := fmt.Sprintf("linekey.%d.", i)
			k, ok := byPos[i]
			if !ok || k.Type == store.KeyNone || keyTypes[k.Type] == 0 {
				c.set(p+"type", 0)
				c.set(p+"value", "")
				c.set(p+"label", "")
				continue
			}
			label := k.Label
			if label == "" && k.Type == store.KeyBLF {
				label = acc.KeyNames[k.Value]
			}
			if label == "" && k.Type == store.KeyPark {
				label = "Park " + k.Value
			}
			if label == "" && k.Type == store.KeyLine {
				label = acc.Number
			}
			if label == "" {
				label = k.Value
			}
			value := k.Value
			if !store.KeyNeedsValue(k.Type) {
				value = ""
			}
			typ := keyTypes[k.Type]
			// do not disturb and forwarding are switched in the PBX (feature
			// code as speed dial), so phone, PBX and web UI always agree
			switch {
			case k.Type == store.KeyDND && s.Codes[store.FeatDND] != "":
				typ, value = keyTypes[store.KeySpeedDial], s.Codes[store.FeatDND]
			case k.Type == store.KeyForward && s.Codes[store.FeatForwardAlways] != "":
				typ, value = keyTypes[store.KeySpeedDial], s.Codes[store.FeatForwardAlways]+k.Value
			}
			c.set(p+"type", typ)
			c.set(p+"line", 1)
			c.set(p+"value", value)
			c.set(p+"label", label)
			if k.Type == store.KeyBLF {
				c.set(p+"extension", s.Codes[store.FeatDirectedPickup])
			} else {
				c.set(p+"extension", "")
			}
		}
	}
	appendExtra(&c, extra)
	return merge(c.b.String())
}

func appendExtra(c *cfg, extra []string) {
	written := false
	for _, e := range extra {
		if strings.TrimSpace(e) == "" {
			continue
		}
		if !written {
			c.comment("additional settings")
			written = true
		}
		c.b.WriteString(strings.TrimSpace(strings.ReplaceAll(e, "\r", "")) + "\n")
	}
}

// merge makes later settings override earlier ones: the value of the last
// occurrence of a key moves to its first position and later duplicates are
// dropped, so every key appears once.
func merge(text string) string {
	lines := strings.Split(text, "\n")
	key := func(l string) string {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ";") {
			return ""
		}
		k, _, ok := strings.Cut(t, "=")
		if !ok {
			return ""
		}
		return strings.TrimSpace(k)
	}
	last := map[string]string{}
	for _, l := range lines {
		if k := key(l); k != "" {
			last[k] = strings.TrimSpace(l)
		}
	}
	seen := map[string]bool{}
	out := lines[:0]
	for _, l := range lines {
		k := key(l)
		if k == "" {
			out = append(out, l)
			continue
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, last[k])
	}
	return strings.Join(out, "\n")
}

// --- remote phonebook ---

type ypEntry struct {
	Name      string   `xml:"Name"`
	Telephone []string `xml:"Telephone"`
}

type ypMenu struct {
	XMLName xml.Name  `xml:"YealinkIPPhoneDirectory"`
	Entries []ypEntry `xml:"DirectoryEntry"`
}

// Phonebook builds a Yealink remote phonebook (XML). Numbers are converted to
// dial strings with dial; extensions come first.
func Phonebook(exts []store.Extension, contacts []store.Contact, dial func(string) string) ([]byte, error) {
	var m ypMenu
	es := append([]store.Extension(nil), exts...)
	sort.Slice(es, func(i, j int) bool { return es[i].Number < es[j].Number })
	for _, e := range es {
		if !e.Enabled {
			continue
		}
		m.Entries = append(m.Entries, ypEntry{Name: e.Name, Telephone: []string{e.Number}})
	}
	for _, c := range contacts {
		var tels []string
		for _, n := range []string{c.Phone, c.Mobile, c.Other} {
			if d := dial(n); d != "" {
				tels = append(tels, d)
			}
		}
		if len(tels) == 0 {
			continue
		}
		name := c.Name
		if c.Company != "" && c.Company != c.Name {
			name += " (" + c.Company + ")"
		}
		m.Entries = append(m.Entries, ypEntry{Name: name, Telephone: tels})
	}
	out, err := xml.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}
