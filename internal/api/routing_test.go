package api

import "testing"

func TestTrunksAndRoutes(t *testing.T) {
	e := setup(t)
	e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil)

	code, body, _ := e.do("POST", "/api/v1/trunks", map[string]any{"name": "Telekom"}, map[string]string{"Accept-Language": "de"})
	if code != 422 || body["detail"] != "Name und Server sind Pflicht." {
		t.Fatalf("trunk without host: %d %v", code, body)
	}
	code, body, _ = e.do("POST", "/api/v1/trunks", map[string]any{"name": "Telekom", "host": "127.0.0.1", "port": 25999, "username": "4930123",
		"password": "geheim", "register": false, "base_number": "+49 30 123", "codecs": []string{"pcma", "g722"}}, nil)
	if code != 201 {
		t.Fatalf("create trunk: %d %v", code, body)
	}
	if _, ok := body["password"]; ok || body["has_password"] != true || body["base_number"] != "+4930123" {
		t.Fatalf("trunk output: %v", body)
	}
	tid := int(body["id"].(float64))

	code, body, _ = e.do("POST", "/api/v1/routes/outbound", map[string]any{"name": "Amt", "prefix": "0", "trunk_id": 999}, nil)
	if code != 422 {
		t.Fatalf("route with unknown trunk: %d %v", code, body)
	}
	code, body, _ = e.do("POST", "/api/v1/routes/outbound", map[string]any{"name": "Amt", "prefix": "0", "trunk_id": tid}, nil)
	if code != 201 || body["strip_prefix"] != true || body["enabled"] != true {
		t.Fatalf("route: %d %v", code, body)
	}

	code, body, _ = e.do("POST", "/api/v1/routes/inbound", map[string]any{"name": "Zentrale", "number": "*", "target": "101"}, nil)
	if code != 422 {
		t.Fatalf("route to missing extension: %d %v", code, body)
	}
	_, ext, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Anna"}, nil)

	code, body, _ = e.do("POST", "/api/v1/schedules", map[string]any{"name": "Office", "windows": []map[string]any{{"days": []int{1, 2, 3, 4, 5}, "from": "08:00", "to": "17:00"}},
		"holidays": []string{"12-24", "2026-12-31"}}, nil)
	if code != 201 {
		t.Fatalf("schedule: %d %v", code, body)
	}
	sid := int(body["id"].(float64))
	if code, _, _ := e.do("POST", "/api/v1/schedules", map[string]any{"name": "Kaputt", "windows": []map[string]any{{"days": []int{1}, "from": "8 Uhr", "to": "17:00"}}}, nil); code != 422 {
		t.Fatalf("invalid time: %d", code)
	}
	code, body, _ = e.do("POST", "/api/v1/routes/inbound", map[string]any{"name": "Zentrale", "number": "*", "target": "101", "schedule_id": sid, "offhours_target": "101"}, nil)
	if code != 201 || body["offhours_target_type"] != "extension" {
		t.Fatalf("inbound route: %d %v", code, body)
	}

	eid := int(ext["id"].(float64))
	code, body, _ = e.do("GET", "/api/v1/extensions/"+itoa(eid)+"/permissions", nil, nil)
	if code != 200 || body["international"] != false || body["mobile"] != true {
		t.Fatalf("default permissions: %d %v", code, body)
	}
	code, body, _ = e.do("PUT", "/api/v1/extensions/"+itoa(eid)+"/permissions", map[string]any{"internal": true, "national": true, "mobile": false,
		"international": true, "special": false, "allowed_trunks": []int{tid}}, nil)
	if code != 200 {
		t.Fatalf("set permissions: %d %v", code, body)
	}

	_, _, list := e.do("GET", "/api/v1/trunks", nil, nil)
	if len(list) != 1 {
		t.Fatalf("trunks: %v", list)
	}
	st := list[0].(map[string]any)["status"].(map[string]any)
	if st["state"] != "static" {
		t.Fatalf("status without registration: %v", st)
	}

	// deleting the trunk takes the route with it
	if code, _, _ := e.do("DELETE", "/api/v1/trunks/"+itoa(tid), nil, nil); code != 204 {
		t.Fatalf("delete trunk: %d", code)
	}
	if _, _, routes := e.do("GET", "/api/v1/routes/outbound", nil, nil); len(routes) != 0 {
		t.Fatalf("route not deleted along with trunk: %v", routes)
	}
}

func TestGroupsAndChainsAPI(t *testing.T) {
	e := setup(t)
	e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil)
	e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Anna"}, nil)
	e.do("POST", "/api/v1/extensions", map[string]any{"number": "102", "name": "Ben"}, nil)

	code, body, _ := e.do("POST", "/api/v1/groups", map[string]any{"name": "Vertrieb", "number": "101", "members": []string{"101"}}, nil)
	if code != 409 {
		t.Fatalf("extension number for group: %d %v", code, body)
	}
	code, body, _ = e.do("POST", "/api/v1/groups", map[string]any{"name": "Vertrieb", "number": "600", "strategy": "sequential", "members": []string{"102", "101", "102"}}, nil)
	if code != 201 || len(body["members"].([]any)) != 2 || body["ring_seconds"].(float64) != 20 {
		t.Fatalf("group: %d %v", code, body)
	}
	gid := int(body["id"].(float64))
	code, body, _ = e.do("POST", "/api/v1/ringchains", map[string]any{"name": "Zentrale", "number": "600", "steps": []any{}}, nil)
	if code != 409 {
		t.Fatalf("duplicate number chain/group: %d %v", code, body)
	}
	code, body, _ = e.do("POST", "/api/v1/ringchains", map[string]any{"name": "Zentrale", "number": "700", "steps": []any{
		map[string]any{"target_type": "extension", "target": "101", "seconds": 15},
		map[string]any{"target_type": "group", "target": itoa(gid), "seconds": 30, "continue_ringing": true},
		map[string]any{"target_type": "external", "target": "00301234567", "seconds": 30},
	}}, nil)
	if code != 201 || len(body["steps"].([]any)) != 3 {
		t.Fatalf("chain: %d %v", code, body)
	}
	cid := int(body["id"].(float64))
	code, body, _ = e.do("POST", "/api/v1/routes/inbound", map[string]any{"name": "Zentrale", "number": "0", "target_type": "chain", "target": itoa(cid)}, nil)
	if code != 201 {
		t.Fatalf("route to chain: %d %v", code, body)
	}
	if code, _, _ := e.do("DELETE", "/api/v1/ringchains/"+itoa(cid), nil, nil); code != 409 {
		t.Fatalf("chain in use was deleted: %d", code)
	}
	if code, _, _ := e.do("DELETE", "/api/v1/groups/"+itoa(gid), nil, nil); code != 409 {
		t.Fatalf("group in use was deleted: %d", code)
	}
	_, _, exts := e.do("GET", "/api/v1/extensions", nil, nil)
	id := int(exts[0].(map[string]any)["id"].(float64))
	code, body, _ = e.do("PATCH", "/api/v1/extensions/"+itoa(id), map[string]any{"forward": map[string]any{"no_answer": "600", "no_answer_seconds": 15}}, nil)
	if code != 200 || body["forward"].(map[string]any)["no_answer"] != "600" {
		t.Fatalf("forwarding: %d %v", code, body)
	}
	if code, _, _ := e.do("PATCH", "/api/v1/extensions/"+itoa(id), map[string]any{"forward": map[string]any{"always": "101"}}, nil); code != 422 {
		t.Fatalf("forwarding to itself: %d", code)
	}
}

func TestTimeControl(t *testing.T) {
	e := setup(t)
	e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil)

	code, _, list := e.do("GET", "/api/v1/holidays/regions", nil, map[string]string{"Accept-Language": "de"})
	if code != 200 || len(list) != 19 {
		t.Fatalf("regions: %d %d", code, len(list))
	}
	code, _, list = e.do("GET", "/api/v1/holidays?region=DE-BY&year=2026", nil, map[string]string{"Accept-Language": "de"})
	if code != 200 || len(list) != 12 || list[0].(map[string]any)["name"] != "Neujahr" {
		t.Fatalf("holidays: %d %v", code, list)
	}
	if code, _, _ := e.do("GET", "/api/v1/holidays?region=XX", nil, nil); code != 422 {
		t.Fatalf("unknown region: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/schedules", map[string]any{"name": "X", "holiday_region": "XX"}, nil); code != 422 {
		t.Fatalf("schedule with unknown region: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/schedules", map[string]any{"name": "X", "holidays": []string{"12-24..13-01"}}, nil); code != 422 {
		t.Fatalf("schedule with bad range: %d", code)
	}
	code, body, _ := e.do("POST", "/api/v1/schedules", map[string]any{"name": "Office", "holiday_region": "DE-BY", "holidays": []string{"12-24..12-31"},
		"windows": []map[string]any{{"days": []int{1, 2, 3, 4, 5}, "from": "08:00", "to": "17:00"}}}, nil)
	if code != 201 || body["holiday_region"] != "DE-BY" {
		t.Fatalf("schedule: %d %v", code, body)
	}
	sid := int(body["id"].(float64))
	e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Anna"}, nil)
	_, g1, _ := e.do("POST", "/api/v1/groups", map[string]any{"name": "Sales", "number": "600", "members": []string{"101"}}, nil)
	_, g2, _ := e.do("POST", "/api/v1/groups", map[string]any{"name": "Night", "number": "601", "members": []string{"101"}}, nil)
	gid1, gid2 := int(g1["id"].(float64)), int(g2["id"].(float64))

	if code, _, _ := e.do("POST", "/api/v1/time-rules", map[string]any{"owner_type": "group", "owner_id": gid1, "schedule_id": sid, "target_type": "group", "target": itoa(gid1)}, nil); code != 422 {
		t.Fatalf("rule to itself: %d", code)
	}
	if code, _, _ := e.do("POST", "/api/v1/time-rules", map[string]any{"owner_type": "group", "owner_id": 999, "schedule_id": sid, "target_type": "group", "target": itoa(gid2)}, nil); code != 422 {
		t.Fatalf("rule for missing group: %d", code)
	}
	code, body, _ = e.do("POST", "/api/v1/time-rules", map[string]any{"owner_type": "group", "owner_id": gid1, "schedule_id": sid, "target_type": "group", "target": itoa(gid2), "note": "after hours"}, nil)
	if code != 201 || body["active_when"] != "closed" || body["enabled"] != true {
		t.Fatalf("rule: %d %v", code, body)
	}
	rid := int(body["id"].(float64))
	if code, _, list := e.do("GET", "/api/v1/time-rules", nil, nil); code != 200 || len(list) != 1 {
		t.Fatalf("list rules: %d %v", code, list)
	}
	// the target of a rule cannot be deleted
	if code, _, _ := e.do("DELETE", "/api/v1/groups/"+itoa(gid2), nil, nil); code != 409 {
		t.Fatalf("delete rule target: %d", code)
	}
	code, body, _ = e.do("PUT", "/api/v1/time-rules/"+itoa(rid), map[string]any{"owner_type": "group", "owner_id": gid1, "schedule_id": sid, "active_when": "open", "target_type": "extension", "target": "101", "enabled": false}, nil)
	if code != 200 || body["active_when"] != "open" || body["enabled"] != false || body["active_now"] != false {
		t.Fatalf("update rule: %d %v", code, body)
	}
	// deleting the owner deletes its rules
	if code, _, _ := e.do("DELETE", "/api/v1/groups/"+itoa(gid1), nil, nil); code != 204 {
		t.Fatalf("delete owner: %d", code)
	}
	if code, _, _ := e.do("DELETE", "/api/v1/time-rules/"+itoa(rid), nil, nil); code != 404 {
		t.Fatalf("rule of deleted owner: %d", code)
	}
}
