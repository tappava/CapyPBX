package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"capypbx/internal/auth"
	"capypbx/internal/config"
	"capypbx/internal/events"
	"capypbx/internal/i18n"
	"capypbx/internal/logging"
	"capypbx/internal/mcp"
	"capypbx/internal/provision"
	"capypbx/internal/secret"
	"capypbx/internal/security"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

type env struct {
	t      *testing.T
	srv    *httptest.Server
	st     *store.Store
	cookie string
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := events.New()
	guard, _ := security.New(ctx, st, bus, log)
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	box, _ := secret.New(key)
	logs, _ := logging.New(logging.Options{})
	sipSrv, err := sipcore.New(config.SIPConfig{Realm: "test"}, config.RTPConfig{PortMin: 44000, PortMax: 44099}, st, bus, guard, log)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := auth.HashPassword("geheim-passwort")
	if err := st.CreateUser(ctx, &store.User{Username: "admin", PasswordHash: h, Language: "de", Role: "admin"}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	prov := provision.New(st, box, guard, bus, log, t.TempDir(), ":8080", ":5060", "test")
	sipSrv.SetProvisioner(prov)
	mux.Handle("/prov/", prov)
	agents := mcp.New(st, auth.New(st), guard, bus, prov, log, "test")
	agents.SetAPI(mux)
	mux.Handle(mcp.Path, agents)
	Mount(mux, Deps{MCP: agents, Store: st, Auth: auth.New(st), Guard: guard, Bus: bus, SIP: sipSrv, I18n: cat, Secret: box, Prov: prov,
		Logging: logs, Log: log, Realm: "test", Version: "test", DefaultLang: "de"})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, st: st}
}

func (e *env) do(method, path string, body any, hdr map[string]string) (int, map[string]any, []any) {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, r)
	req.Header.Set("Content-Type", "application/json")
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
	if c := res.Header.Get("Set-Cookie"); strings.HasPrefix(c, auth.CookieName+"=") {
		e.cookie = strings.SplitN(c, ";", 2)[0]
	}
	raw, _ := io.ReadAll(res.Body)
	var obj map[string]any
	var arr []any
	if len(raw) > 0 && raw[0] == '[' {
		_ = json.Unmarshal(raw, &arr)
	} else {
		_ = json.Unmarshal(raw, &obj)
	}
	return res.StatusCode, obj, arr
}

func TestLoginRequiredAndLocalizedErrors(t *testing.T) {
	e := setup(t)
	code, body, _ := e.do("GET", "/api/v1/extensions", nil, map[string]string{"Accept-Language": "de"})
	if code != 401 || body["detail"] != "Bitte anmelden." {
		t.Fatalf("without login: %d %v", code, body)
	}
	code, body, _ = e.do("GET", "/api/v1/extensions", nil, map[string]string{"Accept-Language": "en"})
	if code != 401 || body["detail"] != "Please sign in." {
		t.Fatalf("english: %d %v", code, body)
	}
	code, _, _ = e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "falsch"}, nil)
	if code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	code, _, _ = e.do("GET", "/api/v1/system/info", nil, nil)
	if code != 200 {
		t.Fatalf("system/info is public: %d", code)
	}
}

func TestExtensionLifecycle(t *testing.T) {
	e := setup(t)
	if code, _, _ := e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	code, body, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Anna"}, nil)
	if code != 201 {
		t.Fatalf("create: %d %v", code, body)
	}
	sip := body["sip"].(map[string]any)
	if len(sip["password"].(string)) < 12 || body["status"] != "offline" {
		t.Fatalf("response: %v", body)
	}
	id := int(body["id"].(float64))
	ext, _ := e.st.GetExtensionByNumber(context.Background(), "101")
	if ext.SIPHA1 != sipcore.HA1("101", "test", sip["password"].(string)) {
		t.Fatal("ha1 is wrong")
	}

	code, body, _ = e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "Doppelt"}, nil)
	if code != 409 {
		t.Fatalf("duplicate number: %d %v", code, body)
	}
	code, body, _ = e.do("PATCH", "/api/v1/extensions/"+itoa(id), map[string]any{"dnd": true, "codecs": []string{"pcma", "g722"}}, nil)
	if code != 200 || body["dnd"] != true || body["codecs"].([]any)[0] != "pcma" {
		t.Fatalf("update: %d %v", code, body)
	}
	code, _, _ = e.do("PATCH", "/api/v1/extensions/"+itoa(id), map[string]any{"codecs": []string{"gsm"}}, nil)
	if code != 422 {
		t.Fatalf("unknown codec: %d", code)
	}
	// changing the number recomputes HA1
	e.do("PATCH", "/api/v1/extensions/"+itoa(id), map[string]any{"number": "111"}, nil)
	ext, _ = e.st.GetExtensionByNumber(context.Background(), "111")
	if ext.SIPHA1 != sipcore.HA1("111", "test", sip["password"].(string)) {
		t.Fatal("ha1 not recomputed after number change")
	}
	_, _, list := e.do("GET", "/api/v1/extensions", nil, nil)
	if len(list) != 1 {
		t.Fatalf("list: %v", list)
	}
	audit, _ := e.st.ListAudit(context.Background(), 10)
	if len(audit) < 3 || audit[len(audit)-1].Action != "login" {
		t.Fatalf("audit-log: %+v", audit)
	}
	if code, _, _ := e.do("DELETE", "/api/v1/extensions/"+itoa(id), nil, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
}

func TestAPIKeyScopes(t *testing.T) {
	e := setup(t)
	e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil)
	code, body, _ := e.do("POST", "/api/v1/api-keys", map[string]any{"name": "Leser", "scopes": []string{"read"}}, nil)
	if code != 200 && code != 201 {
		t.Fatalf("key: %d %v", code, body)
	}
	key := body["key"].(string)
	e.cookie = ""
	bearer := map[string]string{"Authorization": "Bearer " + key}
	if code, _, _ := e.do("GET", "/api/v1/extensions", nil, bearer); code != 200 {
		t.Fatalf("read with key: %d", code)
	}
	code, body, _ = e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "x"}, bearer)
	if code != 403 {
		t.Fatalf("write with read-only key: %d %v", code, body)
	}
	if code, _, _ := e.do("GET", "/api/v1/extensions", nil, map[string]string{"Authorization": "Bearer tfa_wrong_x"}); code != 401 {
		t.Fatalf("wrong key: %d", code)
	}
}

func TestCSRFProtection(t *testing.T) {
	e := setup(t)
	e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "geheim-passwort"}, nil)
	code, _, _ := e.do("POST", "/api/v1/extensions", map[string]any{"number": "101", "name": "x"}, map[string]string{"Origin": "http://evil.example"})
	if code != 403 {
		t.Fatalf("foreign origin: %d", code)
	}
}

func TestOpenAPIHasAllOperations(t *testing.T) {
	e := setup(t)
	res, err := http.Get(e.srv.URL + "/api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
			Summary     string `json:"summary"`
		} `json:"paths"`
	}
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	for path, ops := range doc.Paths {
		if !strings.HasPrefix(path, "/api/v1/") {
			t.Errorf("path without version: %s", path)
		}
		for m, o := range ops {
			if o.Summary == "" || o.OperationID == "" {
				t.Errorf("%s %s without description", m, path)
			}
		}
	}
	if _, ok := doc.Paths["/api/v1/extensions"]; !ok {
		t.Error("/api/v1/extensions missing from the docs")
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}

// Huma ignores the parameters of embedded types that are not exported: the
// request then works with zero values. Every placeholder of a path must be read.
func TestEveryPathParameterIsRead(t *testing.T) {
	e := setup(t)
	_, spec, _ := e.do("GET", "/api/openapi.json", nil, nil)
	paths, _ := spec["paths"].(map[string]any)
	if len(paths) == 0 {
		t.Fatal("no paths in the OpenAPI description")
	}
	params := func(o any) map[string]bool {
		out := map[string]bool{}
		l, _ := o.(map[string]any)["parameters"].([]any)
		for _, p := range l {
			out[p.(map[string]any)["name"].(string)] = true
		}
		return out
	}
	placeholder := regexp.MustCompile(`{(\w+)}`)
	for p, ops := range paths {
		for m, o := range ops.(map[string]any) {
			for _, n := range placeholder.FindAllStringSubmatch(p, -1) {
				if !params(o)[n[1]] {
					t.Errorf("%s %s does not read {%s}", m, p, n[1])
				}
			}
		}
	}
	for _, p := range []string{"/api/v1/backups/restore", "/api/v1/backups/targets/{id}/files/{name}/restore"} {
		if ps := params(paths[p].(map[string]any)["post"]); !ps["apply"] || !ps["password"] {
			t.Errorf("%s does not read apply and password", p)
		}
	}
}
