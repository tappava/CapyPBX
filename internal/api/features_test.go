package api

import (
	"fmt"
	"testing"
)

func TestFeatureCodesAndBlocklistAPI(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	code, _, list := e.do("GET", "/api/v1/feature-codes", nil, nil)
	if code != 200 || len(list) < 15 {
		t.Fatalf("list: %d %v", code, list)
	}
	code, _, list = e.do("PUT", "/api/v1/feature-codes", []map[string]any{{"feature": "dnd", "code": "#76", "enabled": true}}, nil)
	if code != 200 {
		t.Fatalf("set: %d", code)
	}
	for _, x := range list {
		m := x.(map[string]any)
		if m["feature"] == "dnd" && (m["code"] != "#76" || m["default"] != "*76") {
			t.Fatalf("dnd: %v", m)
		}
	}
	code, body, _ := e.do("PUT", "/api/v1/feature-codes", []map[string]any{{"feature": "agent_pause", "code": "*4", "enabled": true}}, map[string]string{"Accept-Language": "en"})
	if code != 409 {
		t.Fatalf("overlap: %d %v", code, body)
	}
	if code, _, _ := e.do("PUT", "/api/v1/feature-codes", []map[string]any{{"feature": "dnd", "code": "76", "enabled": true}}, nil); code != 422 {
		t.Fatalf("without *: %d", code)
	}
	if code, _, list = e.do("POST", "/api/v1/feature-codes/reset", nil, nil); code != 200 {
		t.Fatalf("reset: %d", code)
	}

	code, body, _ = e.do("POST", "/api/v1/blocklist", map[string]any{"pattern": "+49 900-1234", "note": "spam"}, nil)
	if code != 201 || body["pattern"] != "+499001234" || body["action"] != "reject" {
		t.Fatalf("create: %d %v", code, body)
	}
	if code, _, _ := e.do("POST", "/api/v1/blocklist", map[string]any{"pattern": "+499001234"}, nil); code != 409 {
		t.Fatalf("duplicate: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/blocklist", map[string]any{"pattern": "abc"}, nil); code != 422 {
		t.Fatalf("invalid: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/blocklist", map[string]any{"pattern": "0137*", "action": "target", "target_type": "extension", "target": "999"}, nil); code != 422 {
		t.Fatalf("unknown target: %d", code)
	}
	id := itoa(int(body["id"].(float64)))
	if code, body, _ = e.do("PUT", "/api/v1/blocklist/"+id, map[string]any{"pattern": "+49900*", "action": "announce"}, nil); code != 200 || body["action"] != "announce" {
		t.Fatalf("update: %d %v", code, body)
	}
	if code, body, _ = e.do("PUT", "/api/v1/blocklist/anonymous", map[string]any{"action": "announce"}, nil); code != 200 || body["action"] != "announce" {
		t.Fatalf("anonymous: %d %v", code, body)
	}
	if code, _, _ := e.do("DELETE", "/api/v1/blocklist/"+id, nil, nil); code != 204 && code != 200 {
		t.Fatalf("delete: %d", code)
	}
	code, body, _ = e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Anna", "hide_number": true}, nil)
	if code != 201 || body["hide_number"] != true {
		t.Fatalf("hide_number: %d %v", code, body)
	}
}

func TestParkAPI(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	code, body, _ := e.do("GET", "/api/v1/park/settings", nil, nil)
	if code != 200 || body["number"] != "70" || body["first_slot"] != float64(71) {
		t.Fatalf("defaults: %d %v", code, body)
	}
	if code, _, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "72", "name": "Desk"}, nil); code != 409 {
		t.Fatalf("extension on a parking slot: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "801", "name": "Desk"}, nil); code != 201 {
		t.Fatalf("extension: %d", code)
	}
	if code, _, _ := e.do("PUT", "/api/v1/park/settings", map[string]any{"enabled": true, "number": "800", "first_slot": 801, "slots": 5, "timeout_seconds": 60}, nil); code != 409 {
		t.Fatalf("slot on an extension: %d", code)
	}
	if code, body, _ = e.do("PUT", "/api/v1/park/settings", map[string]any{"enabled": true, "number": "900", "first_slot": 901, "slots": 5, "timeout_seconds": 60}, nil); code != 200 {
		t.Fatalf("set: %d %v", code, body)
	}
	if code, _, list := e.do("GET", "/api/v1/park", nil, nil); code != 200 || len(list) != 0 {
		t.Fatalf("parked: %d %v", code, list)
	}
	if code, _, _ := e.do("PUT", "/api/v1/extensions/1/blf-keys", []map[string]any{{"position": 2, "type": "park", "value": "903"}}, nil); code != 200 {
		t.Fatalf("park key: %d", code)
	}
	if code, _, _ := e.do("PUT", "/api/v1/extensions/1/blf-keys", []map[string]any{{"position": 2, "type": "park", "value": "71"}}, nil); code != 422 {
		t.Fatalf("park key outside the slots: %d", code)
	}
}

func TestRecordingAPI(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	code, body, _ := e.do("GET", "/api/v1/recording/settings", nil, nil)
	if code != 200 || body["mode"] != "off" || body["notice"] != true || body["retention_days"] != float64(30) {
		t.Fatalf("defaults: %d %v", code, body)
	}
	if code, _, _ := e.do("PUT", "/api/v1/recording/settings", map[string]any{"mode": "sometimes", "notice": true, "on_demand": false, "retention_days": 30}, nil); code != 422 {
		t.Fatalf("invalid mode: %d", code)
	}
	if code, body, _ = e.do("PUT", "/api/v1/recording/settings", map[string]any{"mode": "external", "notice": false, "on_demand": true, "retention_days": 90}, nil); code != 200 || body["mode"] != "external" {
		t.Fatalf("set: %d %v", code, body)
	}
	if code, body, _ = e.do("POST", "/api/v1/extensions", map[string]any{"number": "301", "name": "Rec", "record": "never"}, nil); code != 201 || body["record"] != "never" {
		t.Fatalf("extension with record: %d %v", code, body)
	}
	if code, body, _ = e.do("POST", "/api/v1/extensions", map[string]any{"number": "302", "name": "Rec2"}, nil); code != 201 || body["record"] != "default" {
		t.Fatalf("extension default record: %d %v", code, body)
	}
	if code, _, _ := e.do("GET", "/api/v1/call-records/1/recording", nil, nil); code != 404 {
		t.Fatalf("missing recording: %d", code)
	}
	if code, _, list := e.do("GET", "/api/v1/call-records?recorded=true", nil, nil); code != 200 || len(list) != 0 {
		t.Fatalf("recorded calls: %d %v", code, list)
	}
}

func TestConferenceAPI(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	code, body, _ := e.do("POST", "/api/v1/conferences", map[string]any{"number": "850", "name": "Team", "pin": "1234"}, nil)
	if code != 201 || body["max_members"] != float64(10) || body["announce_count"] != true {
		t.Fatalf("create: %d %v", code, body)
	}
	id := int(body["id"].(float64))
	if code, _, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "850", "name": "Desk"}, nil); code != 409 {
		t.Fatalf("extension on a room number: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/conferences", map[string]any{"number": "851", "name": "Bad", "pin": "12a"}, nil); code != 422 {
		t.Fatalf("invalid pin: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/conferences", map[string]any{"number": "852", "name": "Same", "pin": "1", "host_pin": "1"}, nil); code != 422 {
		t.Fatalf("host pin equal to pin: %d", code)
	}
	if code, body, _ = e.do("PUT", fmt.Sprintf("/api/v1/conferences/%d", id), map[string]any{"number": "850", "name": "Team 2", "host_pin": "99", "wait_for_host": true}, nil); code != 200 || body["name"] != "Team 2" || body["wait_for_host"] != true {
		t.Fatalf("update: %d %v", code, body)
	}
	if code, _, list := e.do("GET", "/api/v1/conferences", nil, nil); code != 200 || len(list) != 1 {
		t.Fatalf("list: %d %v", code, list)
	}
	if code, _, _ := e.do("PUT", fmt.Sprintf("/api/v1/conferences/%d/members/1", id), map[string]any{"muted": true}, nil); code != 404 {
		t.Fatalf("mute unknown member: %d", code)
	}
	if code, _, _ := e.do("DELETE", fmt.Sprintf("/api/v1/conferences/%d", id), nil, nil); code != 204 && code != 200 {
		t.Fatalf("delete: %d", code)
	}
}

func TestSearchText(t *testing.T) {
	for in, want := range map[string]string{" 030 123-45 ": "03012345", "+49 (30) 1/2": "+493012", "Dr. No": "Dr. No", "": ""} {
		if got := searchText(in); got != want {
			t.Errorf("searchText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCallRecordsAPI(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	for _, q := range []string{"missed=true&days=1", "answered=true&days=7", "direction=inbound&search=030%20123", "days=0"} {
		if code, _, _ := e.do("GET", "/api/v1/call-records?"+q, nil, nil); code != 200 {
			t.Errorf("%s: %d", q, code)
		}
	}
	if code, _, _ := e.do("GET", "/api/v1/call-records?direction=sideways", nil, nil); code != 422 {
		t.Errorf("invalid direction: %d", code)
	}
}
