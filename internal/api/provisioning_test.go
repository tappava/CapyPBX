package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func (e *env) raw(method, path, ctype, body string, hdr map[string]string) (int, string) {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if e.cookie != "" {
		req.Header.Set("Cookie", e.cookie)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestProvisioningTemplatesAndPhonebook(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	code, set, _ := e.do("GET", "/api/v1/provisioning/settings", nil, nil)
	if code != 200 || !strings.Contains(set["url"].(string), "/prov/") {
		t.Fatalf("settings: %d %v", code, set)
	}
	base := "/prov/" + set["token"].(string) + "/"
	yealink := map[string]string{"User-Agent": "Yealink SIP-T46U 108.86.0.20 80:5e:c0:12:34:56"}

	// wrong token
	if code, _ := e.raw("GET", "/prov/wrong/y000000000028.cfg", "", "", yealink); code != 404 {
		t.Fatalf("wrong token: %d", code)
	}
	// common file and first contact of an unknown phone
	if code, body := e.raw("GET", base+"y000000000028.cfg", "", "", yealink); code != 200 || !strings.Contains(body, "static.auto_provision.server.url") {
		t.Fatalf("common: %d %s", code, body)
	}
	code, body := e.raw("GET", base+"805ec0123456.cfg", "", "", yealink)
	if code != 200 || !strings.Contains(body, "account.1.enable = 0") {
		t.Fatalf("unassigned: %d %s", code, body)
	}
	_, _, devs := e.do("GET", "/api/v1/devices", nil, nil)
	if len(devs) != 1 || devs[0].(map[string]any)["model"] != "T46U" || devs[0].(map[string]any)["provisioned_at"] == nil {
		t.Fatalf("devices: %v", devs)
	}
	devID := itoa(int(devs[0].(map[string]any)["id"].(float64)))

	// extension, line keys, named template with copy, per-device lines
	_, ext, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Anna"}, nil)
	_, ext2, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "102", "name": "Ben"}, nil)
	extID := itoa(int(ext["id"].(float64)))
	if code, _, _ := e.do("PUT", "/api/v1/extensions/"+extID+"/blf-keys", []map[string]any{{"position": 2, "type": "blf", "value": "102"}}, nil); code != 200 {
		t.Fatalf("blf keys: %d", code)
	}
	if code, b, _ := e.do("PUT", "/api/v1/extensions/"+extID+"/blf-keys", []map[string]any{{"position": 2, "type": "blf", "value": "999"}}, nil); code != 422 {
		t.Fatalf("blf unknown target: %d %v", code, b)
	}
	_ = ext2
	code, tpl, _ := e.do("POST", "/api/v1/provisioning/templates", map[string]any{"name": "Reception", "extra": "phone_setting.backlight_time = 30\nlang.gui = French"}, nil)
	if code != 200 && code != 201 {
		t.Fatalf("template: %d %v", code, tpl)
	}
	code, cp, _ := e.do("POST", "/api/v1/provisioning/templates/"+itoa(int(tpl["id"].(float64)))+"/copy", map[string]any{}, nil)
	if (code != 200 && code != 201) || cp["name"] != "Reception (Kopie)" || cp["extra"] != tpl["extra"] {
		t.Fatalf("copy: %d %v", code, cp)
	}
	if code, b, _ := e.do("PUT", "/api/v1/devices/"+devID, map[string]any{"extension_id": ext["id"], "template_id": cp["id"], "label": "Front desk"}, nil); code != 200 || b["extension"] != "101" {
		t.Fatalf("assign: %d %v", code, b)
	}
	e.do("PUT", "/api/v1/provisioning/models/T46U/config", map[string]any{"extra": "phone_setting.backlight_time = 10"}, nil)
	e.do("PUT", "/api/v1/devices/"+devID+"/extra", map[string]any{"extra": "lang.gui = Italian"}, nil)

	_, body = e.raw("GET", base+"805ec0123456.cfg", "", "", yealink)
	for _, want := range []string{"account.1.enable = 1", "account.1.user_name = 101", "linekey.2.type = 16", "linekey.2.label = Ben",
		"phone_setting.backlight_time = 30", "lang.gui = Italian", "remote_phonebook.data.1.url = http://127.0.0.1:8080" + base + "phonebook.xml"} {
		if !strings.Contains(body, want+"\n") {
			t.Errorf("config is missing %q", want)
		}
	}
	if strings.Count(body, "lang.gui =") != 1 || strings.Count(body, "phone_setting.backlight_time =") != 1 {
		t.Errorf("overrides are not merged:\n%s", body)
	}
	// preview with an unsaved draft of the template layer
	code, prev := e.raw("POST", "/api/v1/devices/"+devID+"/config/preview", "application/json", `{"layer":"template","extra":"phone_setting.backlight_time = 99"}`, nil)
	if code != 200 || !strings.Contains(prev, "phone_setting.backlight_time = 99\n") || !strings.Contains(prev, "lang.gui = Italian") {
		t.Fatalf("preview: %d %s", code, prev)
	}

	// phonebook: create, import, export, phones' directory
	if code, b, _ := e.do("POST", "/api/v1/contacts", map[string]any{"name": "Office", "phone": "+49 30 1234567", "speed_dial": "12"}, nil); code != 200 && code != 201 {
		t.Fatalf("contact: %d %v", code, b)
	}
	if code, _, _ := e.do("POST", "/api/v1/contacts", map[string]any{"name": "Other", "phone": "030 1", "speed_dial": "12"}, nil); code != 409 {
		t.Fatalf("duplicate speed dial: %d", code)
	}
	code, imp := e.raw("POST", "/api/v1/contacts/import", "text/plain", "Name;Telefon;Kurzwahl\nACME;+49 89 555;12\n;123;\n", nil)
	if code != 200 || !strings.Contains(imp, `"imported":1`) || !strings.Contains(imp, `"skipped":1`) {
		t.Fatalf("import: %d %s", code, imp)
	}
	code, vcf := e.raw("GET", "/api/v1/contacts/export?format=vcard", "", "", nil)
	if code != 200 || strings.Count(vcf, "BEGIN:VCARD") != 2 {
		t.Fatalf("export: %d %s", code, vcf)
	}
	code, xml := e.raw("GET", base+"phonebook.xml", "", "", yealink)
	if code != 200 || !strings.Contains(xml, "Anna") || !strings.Contains(xml, "ACME") || !strings.Contains(xml, "0004989555") {
		t.Fatalf("phonebook.xml: %d %s", code, xml)
	}
}

func TestTemplateKeysAndExtensionTemplate(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	_, set, _ := e.do("GET", "/api/v1/provisioning/settings", nil, nil)
	base := "/prov/" + set["token"].(string) + "/"
	yealink := map[string]string{"User-Agent": "Yealink SIP-T46U 108.86.0.20 80:5e:c0:12:34:56"}
	e.raw("GET", base+"805ec0123456.cfg", "", "", yealink)
	_, _, devs := e.do("GET", "/api/v1/devices", nil, nil)
	devID := itoa(int(devs[0].(map[string]any)["id"].(float64)))

	_, ext, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Anna"}, nil)
	e.do("POST", "/api/v1/extensions", map[string]any{"number": "102", "name": "Ben"}, nil)
	e.do("POST", "/api/v1/extensions", map[string]any{"number": "103", "name": "Cleo"}, nil)
	extID := itoa(int(ext["id"].(float64)))

	// a template with a key layout
	keys := []map[string]any{{"position": 1, "type": "line"}, {"position": 2, "type": "blf", "value": "102"},
		{"position": 3, "type": "blf", "value": "103"}, {"position": 4, "type": "voicemail", "value": "ignored"}, {"position": 5, "type": "dnd"}}
	if code, b, _ := e.do("POST", "/api/v1/provisioning/templates", map[string]any{"name": "Sales", "model": "T46U",
		"keys": []map[string]any{{"position": 2, "type": "blf", "value": "999"}}}, nil); code != 422 {
		t.Fatalf("template with unknown blf target: %d %v", code, b)
	}
	code, tpl, _ := e.do("POST", "/api/v1/provisioning/templates", map[string]any{"name": "Sales", "model": "T46U", "keys": keys}, nil)
	if code != 200 && code != 201 {
		t.Fatalf("template: %d %v", code, tpl)
	}
	if ks := tpl["keys"].([]any); len(ks) != 5 || ks[3].(map[string]any)["value"] != nil && ks[3].(map[string]any)["value"] != "" || tpl["model"] != "T46U" {
		t.Fatalf("template keys: %v", tpl)
	}
	tplID := tpl["id"]

	// the template follows the extension: assign it to the person, not the phone
	if code, b, _ := e.do("PATCH", "/api/v1/extensions/"+extID, map[string]any{"template_id": tplID}, nil); code != 200 || b["template_id"] != tplID {
		t.Fatalf("extension template: %d %v", code, b)
	}
	e.do("PUT", "/api/v1/devices/"+devID, map[string]any{"extension_id": ext["id"]}, nil)
	// the extension's own key 3 overrides the template, key 5 is blanked
	e.do("PUT", "/api/v1/extensions/"+extID+"/blf-keys", []map[string]any{{"position": 3, "type": "speed_dial", "value": "004930123", "label": "Boss"}, {"position": 5, "type": "none"}}, nil)

	_, body := e.raw("GET", base+"805ec0123456.cfg", "", "", yealink)
	for _, want := range []string{"linekey.1.type = 15", "linekey.1.label = 101", "linekey.2.type = 16", "linekey.2.label = Ben",
		"linekey.3.type = 13", "linekey.3.value = 004930123", "linekey.3.label = Boss", "linekey.4.type = 12", "linekey.4.value =", "linekey.5.type = 0"} {
		if !strings.Contains(body, want+"\n") {
			t.Errorf("config is missing %q", want)
		}
	}

	// inherited keys for the extension's key editor
	code, inh, _ := e.do("GET", "/api/v1/extensions/"+extID+"/inherited-keys", nil, nil)
	if code != 200 || inh["template_name"] != "Sales" || inh["line_keys"].(float64) != 27 || len(inh["keys"].([]any)) != 5 {
		t.Fatalf("inherited: %d %v", code, inh)
	}

	// preview with unsaved template keys
	code, prev := e.raw("POST", "/api/v1/devices/"+devID+"/config/preview", "application/json",
		`{"layer":"template","template_id":`+itoa(int(tplID.(float64)))+`,"extra":"","keys":[{"position":2,"type":"hold"}]}`, nil)
	if code != 200 || !strings.Contains(prev, "linekey.2.type = 4\n") || !strings.Contains(prev, "linekey.3.type = 13\n") || strings.Contains(prev, "linekey.1.type = 15\n") == false {
		t.Fatalf("preview: %d %s", code, prev)
	}

	// a copy keeps the keys; deleting the template frees the extension
	code, cp, _ := e.do("POST", "/api/v1/provisioning/templates/"+itoa(int(tplID.(float64)))+"/copy", map[string]any{}, nil)
	if (code != 200 && code != 201) || len(cp["keys"].([]any)) != 5 {
		t.Fatalf("copy: %d %v", code, cp)
	}
	_, _, list := e.do("GET", "/api/v1/provisioning/templates", nil, nil)
	for _, x := range list {
		if m := x.(map[string]any); m["id"] == tplID && m["extensions"].(float64) != 1 {
			t.Fatalf("extension count: %v", m)
		}
	}
	e.do("DELETE", "/api/v1/provisioning/templates/"+itoa(int(tplID.(float64))), nil, nil)
	if _, b, _ := e.do("GET", "/api/v1/extensions/"+extID, nil, nil); b["template_id"] != nil {
		t.Fatalf("template still set after delete: %v", b)
	}
}
