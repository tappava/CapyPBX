// Command apidoc writes docs/api-reference.md from the OpenAPI description.
//
//	go run ./tools/apidoc > docs/api-reference.md
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"capypbx/internal/app"
)

type operation struct {
	Summary     string   `json:"summary"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

func main() {
	b, err := app.OpenAPI()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var spec struct {
		Paths map[string]map[string]operation `json:"paths"`
	}
	if err := json.Unmarshal(b, &spec); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	type row struct{ method, path, summary string }
	byTag := map[string][]row{}
	for path, ops := range spec.Paths {
		for method, op := range ops {
			tag := "Other"
			if len(op.Tags) > 0 {
				tag = op.Tags[0]
			}
			byTag[tag] = append(byTag[tag], row{strings.ToUpper(method), "/api/v1" + strings.TrimPrefix(path, "/api/v1"), op.Summary})
		}
	}
	tags := make([]string, 0, len(byTag))
	for t := range byTag {
		tags = append(tags, t)
	}
	sort.Strings(tags)

	var sb strings.Builder
	sb.WriteString("# API reference\n\n")
	sb.WriteString("Generated from the OpenAPI description with `go run ./tools/apidoc > docs/api-reference.md`.\n")
	sb.WriteString("Request and response fields, examples and a \"try it\" button are in the interactive docs at\n")
	sb.WriteString("`http://<pbx>:8080/api/docs`. The raw description: `capypbx openapi` or `/api/openapi.json`.\n\n")
	sb.WriteString("Contents: ")
	for i, t := range tags {
		if i > 0 {
			sb.WriteString(" · ")
		}
		fmt.Fprintf(&sb, "[%s](#%s)", t, anchor(t))
	}
	sb.WriteString("\n")
	order := map[string]int{"GET": 0, "POST": 1, "PUT": 2, "PATCH": 3, "DELETE": 4}
	for _, t := range tags {
		rows := byTag[t]
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].path != rows[j].path {
				return rows[i].path < rows[j].path
			}
			return order[rows[i].method] < order[rows[j].method]
		})
		fmt.Fprintf(&sb, "\n## %s\n\n| Method | Path | What it does |\n|---|---|---|\n", t)
		for _, r := range rows {
			fmt.Fprintf(&sb, "| %s | `%s` | %s |\n", r.method, r.path, strings.ReplaceAll(r.summary, "|", "\\|"))
		}
	}
	os.Stdout.WriteString(sb.String())
}

func anchor(s string) string {
	s = strings.ToLower(s)
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			sb.WriteRune(r)
		case r == ' ':
			sb.WriteRune('-')
		}
	}
	return sb.String()
}
