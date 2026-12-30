package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"capypbx/internal/auth"
)

type level int

const (
	levelRead     level = iota
	levelChange         // harmless changes by the agent itself
	levelApproved       // approved by a person, or taking a change back
)

// route is an operation of the API that agents can reach. For writes with an
// object as body, fields lists the only fields that may be sent.
type route struct {
	method string
	path   *regexp.Regexp
	level  level
	fields []string
}

func rt(method, path string, l level, fields ...string) route {
	return route{method, regexp.MustCompile("^" + strings.ReplaceAll(path, "{id}", "[0-9]+") + "$"), l, fields}
}

// routes is everything agents can reach. Trunks, routes, passwords, users,
// keys, permissions, network, backups, recordings and logs are left out on
// purpose; a test checks that none of them slips in.
var routes = []route{
	rt("GET", "/call-records", levelRead),
	rt("GET", "/calls", levelRead),
	rt("GET", "/extensions", levelRead),
	rt("GET", "/extensions/{id}", levelRead),
	rt("GET", "/extensions/{id}/blf-keys", levelRead),
	rt("GET", "/devices", levelRead),
	rt("GET", "/dashboard", levelRead),
	rt("GET", "/queues", levelRead),
	rt("GET", "/queues/{id}/live", levelRead),
	rt("GET", "/queues/{id}/stats", levelRead),
	rt("GET", "/contacts", levelRead),
	rt("GET", "/blocklist", levelRead),
	rt("GET", "/conferences", levelRead),
	rt("GET", "/provisioning/templates", levelRead),

	rt("PATCH", "/extensions/{id}", levelChange, "dnd", "hide_number", "forward"),
	rt("POST", "/blocklist", levelChange, "pattern", "action", "note"),
	rt("DELETE", "/blocklist/{id}", levelChange),
	rt("POST", "/conferences", levelChange, "name", "number", "pin"),

	rt("PATCH", "/extensions/{id}", levelApproved, "dnd", "hide_number", "forward", "name", "template_id"),
	rt("POST", "/extensions", levelApproved, "number", "name"),
	rt("DELETE", "/extensions/{id}", levelApproved),
	rt("PUT", "/extensions/{id}/blf-keys", levelApproved),
	rt("DELETE", "/conferences/{id}", levelApproved),
	// putting back a block list entry that an agent removed
	rt("POST", "/blocklist", levelApproved, "pattern", "action", "target_type", "target", "note", "expires_at"),
}

func permitted(method, path string, l level, body []byte) bool {
	path, _, _ = strings.Cut(path, "?")
	for _, r := range routes {
		if r.method != method || r.level > l || !r.path.MatchString(path) {
			continue
		}
		if len(r.fields) == 0 {
			return true
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(body, &m) != nil {
			continue
		}
		ok := true
		for k := range m {
			ok = ok && slices.Contains(r.fields, k)
		}
		if ok {
			return true
		}
	}
	return false
}

// client calls the PBX's own API inside the process.
type client struct {
	s      *Service
	p      *auth.Principal
	remote string
	level  level
}

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }
func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
}
func (r *recorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(b)
}

func (c client) do(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	if !permitted(method, path, c.level, body) {
		c.s.log.Error("agent request outside the permitted operations", "method", method, "path", path)
		return errors.New("not allowed for AI agents")
	}
	req, err := http.NewRequestWithContext(auth.WithInternal(ctx, c.p), method, "http://pbx/api/v1"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.RemoteAddr = c.remote
	req.Header.Set("Accept-Language", "en")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &recorder{header: http.Header{}}
	c.s.api.ServeHTTP(rec, req)
	if rec.status >= 400 {
		var e struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(rec.body.Bytes(), &e)
		msg := e.Detail
		if msg == "" {
			msg = e.Title
		}
		if msg == "" {
			msg = fmt.Sprintf("the PBX answered with status %d", rec.status)
		}
		for _, x := range e.Errors {
			msg += "; " + x.Message
		}
		return errors.New(msg)
	}
	if out != nil {
		return json.Unmarshal(rec.body.Bytes(), out)
	}
	return nil
}
