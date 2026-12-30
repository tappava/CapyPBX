package provision

import (
	"strings"
	"testing"

	"capypbx/internal/store"
)

func settingsForTest() Settings {
	return Settings{BaseURL: "http://192.168.1.2:8080/prov/tok/", SIPHost: "192.168.1.2", SIPPort: 5060, Transport: "udp", TimeZone: "+1",
		TimeZoneName: "Germany(Berlin)", NTPServer: "pool.ntp.org", AdminPassword: "secret", RepeatMinutes: 1440,
		PhonebookName: "CapyPBX",
		Codes:         map[string]string{store.FeatDirectedPickup: "**", store.FeatGroupPickup: "*8", store.FeatVoicemail: "*97"}}
}

func value(cfg, key string) (string, int) {
	n, v := 0, ""
	for _, l := range strings.Split(cfg, "\n") {
		k, val, ok := strings.Cut(l, "=")
		if ok && strings.TrimSpace(k) == key {
			n++
			v = strings.TrimSpace(val)
		}
	}
	return v, n
}

func TestDeviceConfigAssigned(t *testing.T) {
	acc := &Account{Number: "101", Name: "Anna", Password: "pw", Language: "de", Codecs: []string{"g722", "pcma"},
		Keys:     []store.BLFKey{{Position: 2, Type: store.KeyBLF, Value: "102"}, {Position: 3, Type: store.KeySpeedDial, Value: "00301234", Label: "Office"}},
		KeyNames: map[string]string{"102": "Bob"}}
	cfg := DeviceConfig(settingsForTest(), ModelInfo("T46U"), acc, "phone_setting.backlight_time = 60", "account.1.sip_server.1.expires = 120")
	for key, want := range map[string]string{
		"account.1.enable": "1", "account.1.user_name": "101", "account.1.password": "pw", "account.1.sip_server.1.address": "192.168.1.2",
		"linekey.1.type": "15", "linekey.2.type": "16", "linekey.2.value": "102", "linekey.2.label": "Bob", "linekey.2.extension": "**",
		"linekey.3.type": "13", "linekey.3.value": "00301234", "account.1.codec.pcmu.enable": "0", "account.1.codec.g722.priority": "1",
		"phone_setting.backlight_time": "60", "account.1.sip_server.1.expires": "120",
		"static.auto_provision.server.url": "http://192.168.1.2:8080/prov/tok/",
	} {
		got, n := value(cfg, key)
		if got != want || n != 1 {
			t.Errorf("%s = %q (%d times), want %q once", key, got, n, want)
		}
	}
	if !strings.HasPrefix(cfg, "#!version:1.0.0.1\n") {
		t.Error("missing version line")
	}
}

func TestDeviceConfigUnassigned(t *testing.T) {
	cfg := DeviceConfig(settingsForTest(), ModelInfo("T31P"), nil)
	if v, _ := value(cfg, "account.1.enable"); v != "0" {
		t.Errorf("account enabled: %q", v)
	}
	if v, _ := value(cfg, "static.auto_provision.repeat.minutes"); v != "2" {
		t.Errorf("repeat = %q, want 2", v)
	}
}

func TestMergeKeepsFirstPositionAndLastValue(t *testing.T) {
	got := merge("#!version:1.0.0.1\na = 1\nb = 2\n## extra\na = 3\nc = 4\n")
	want := "#!version:1.0.0.1\na = 3\nb = 2\n## extra\nc = 4\n"
	if got != want {
		t.Fatalf("merge:\n%s\nwant:\n%s", got, want)
	}
}

func TestPhonebookXML(t *testing.T) {
	exts := []store.Extension{{Number: "102", Name: "Bob", Enabled: true}, {Number: "101", Name: "Anna & Co", Enabled: true}, {Number: "103", Name: "Off"}}
	cs := []store.Contact{{Name: "Office", Phone: "+49301234", Mobile: "0171 1"}}
	b, err := Phonebook(exts, cs, func(n string) string { return "0" + n })
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "<YealinkIPPhoneDirectory>") || !strings.Contains(s, "Anna &amp; Co") || strings.Contains(s, ">Off<") ||
		strings.Index(s, "101") > strings.Index(s, "102") || !strings.Contains(s, "Office") {
		t.Fatalf("phonebook xml:\n%s", s)
	}
}

func TestParseUserAgent(t *testing.T) {
	m, fw, mac := ParseUserAgent("Yealink SIP-T46U 108.86.0.20 80:5e:c0:12:34:56")
	if m != "T46U" || fw != "108.86.0.20" || mac != "805ec0123456" {
		t.Fatalf("got %q %q %q", m, fw, mac)
	}
}
