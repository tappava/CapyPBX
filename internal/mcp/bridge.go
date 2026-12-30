package mcp

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// DefaultURL is the MCP address of a PBX on the same computer.
const DefaultURL = "http://127.0.0.1:8080" + Path

type bearer struct {
	key  string
	next http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.key)
	return b.next.RoundTrip(r)
}

// Bridge passes MCP between a program that starts it and the PBX, for
// programs that cannot connect to a network address themselves. It ends when
// the program closes the connection.
func Bridge(ctx context.Context, pbx, key, version string, t sdk.Transport) error {
	u, err := url.Parse(pbx)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("invalid address %q", pbx)
	}
	if !localHost(u.Host) {
		return fmt.Errorf("%s is not an address in the local network", u.Hostname())
	}
	if key == "" {
		return errors.New("no agent key given (web UI: Settings, AI agents)")
	}
	direct := http.DefaultTransport.(*http.Transport).Clone()
	direct.Proxy = nil // the PBX is in the local network
	hc := &http.Client{Transport: bearer{key, direct}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	impl := &sdk.Implementation{Name: "capypbx-bridge", Title: "CapyPBX", Version: version}
	c := sdk.NewClient(impl, &sdk.ClientOptions{Capabilities: &sdk.ClientCapabilities{}})
	start, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cs, err := c.Connect(start, &sdk.StreamableClientTransport{Endpoint: pbx, HTTPClient: hc, DisableStandaloneSSE: true}, nil)
	if err != nil {
		return fmt.Errorf("connect to the PBX at %s: %w", pbx, err)
	}
	defer cs.Close()
	tools, err := cs.ListTools(start, nil)
	if err != nil {
		return fmt.Errorf("list tools: %w", err)
	}
	opts := &sdk.ServerOptions{Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}}}
	if r := cs.InitializeResult(); r != nil {
		opts.Instructions = r.Instructions
	}
	srv := sdk.NewServer(impl, opts)
	for _, tl := range tools.Tools {
		srv.AddTool(tl, func(ctx context.Context, r *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			args := r.Params.Arguments
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			return cs.CallTool(ctx, &sdk.CallToolParams{Name: r.Params.Name, Arguments: args})
		})
	}
	return srv.Run(ctx, t)
}

// WriteBundle writes the extension for Claude Desktop: a zip file with a
// manifest and this program, which Claude Desktop starts as a bridge.
func WriteBundle(w io.Writer, exe, pbx, version string) error {
	platform, entry := runtime.GOOS, "server/capypbx"
	if platform == "windows" {
		platform, entry = "win32", entry+".exe"
	}
	if version == "" || version[0] < '0' || version[0] > '9' {
		version = "0.0.0"
	}
	manifest := map[string]any{
		"manifest_version": "0.3",
		"name":             "capypbx",
		"display_name":     "CapyPBX",
		"version":          version,
		"description":      "Use the PBX in your local network: calls, extensions, forwarding, block list and conference rooms.",
		"author":           map[string]any{"name": "CapyPBX"},
		"tools_generated":  true,
		"server": map[string]any{
			"type": "binary", "entry_point": entry,
			"mcp_config": map[string]any{
				"command": "${__dirname}/" + entry,
				"args":    []string{"mcp"},
				"env":     map[string]string{"TFA_MCP_URL": "${user_config.url}", "TFA_MCP_KEY": "${user_config.key}"},
			},
		},
		"compatibility": map[string]any{"platforms": []string{platform}},
		"user_config": map[string]any{
			"url": map[string]any{"type": "string", "title": "Address of the PBX", "description": "Shown in the web UI under Settings, AI agents", "default": pbx, "required": true},
			"key": map[string]any{"type": "string", "title": "Agent key", "description": "Created in the web UI under Settings, AI agents", "sensitive": true, "required": true},
		},
	}
	m, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	f, err := z.Create("manifest.json")
	if err != nil {
		return err
	}
	if _, err := f.Write(m); err != nil {
		return err
	}
	src, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer src.Close()
	h := &zip.FileHeader{Name: entry, Method: zip.Deflate}
	h.SetMode(0o755)
	if f, err = z.CreateHeader(h); err != nil {
		return err
	}
	if _, err := io.Copy(f, src); err != nil {
		return err
	}
	return z.Close()
}
