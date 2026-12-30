// CapyPBX: a SIP PBX in a single file.
//
// Usage:
//
//	capypbx                      start the PBX (data in .\data next to the .exe)
//	capypbx -data D:\pbx         use another data directory
//	capypbx openapi              print the OpenAPI description (JSON)
//	capypbx mcp                  connect an AI program on this computer to the PBX (stdio)
//	capypbx mcp-bundle           write the extension for Claude Desktop (.mcpb)
//	capypbx version              show the version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"capypbx/internal/app"
	"capypbx/internal/config"
	"capypbx/internal/mcp"
)

func main() {
	dataDir := flag.String("data", config.DefaultDataDir(), "data directory (database, logs, keys)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "CapyPBX %s\n\nUsage: %s [-data DIR] [version | openapi | mcp | mcp-bundle]\n\n", app.Version, filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
	flag.Parse()
	dir, err := filepath.Abs(*dataDir)
	if err != nil {
		fail(err)
	}

	switch flag.Arg(0) {
	case "version":
		fmt.Println(app.Version)
		return
	case "openapi":
		// Prints the OpenAPI description, e.g. to generate a client without a running PBX.
		b, err := app.OpenAPI()
		if err != nil {
			fail(err)
		}
		os.Stdout.Write(b)
		return
	case "mcp":
		runMCP(flag.Args()[1:])
		return
	case "mcp-bundle":
		writeBundle(flag.Args()[1:])
		return
	case "":
	default:
		flag.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, app.Options{DataDir: dir, Interactive: true}); err != nil {
		fail(err)
	}
}

// runMCP connects a program that starts it (Claude Desktop, Claude Code, Codex)
// to the PBX in the local network. Standard output belongs to the protocol.
func runMCP(args []string) {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	url := fs.String("url", envOr("TFA_MCP_URL", mcp.DefaultURL), "MCP address of the PBX (or TFA_MCP_URL)")
	key := fs.String("key", "", "agent key (better set TFA_MCP_KEY, other programs can see the command line)")
	_ = fs.Parse(args)
	if *key == "" {
		*key = os.Getenv("TFA_MCP_KEY")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcp.Bridge(ctx, *url, *key, app.Version, &sdk.StdioTransport{}); err != nil && ctx.Err() == nil {
		fail(err)
	}
}

func writeBundle(args []string) {
	fs := flag.NewFlagSet("mcp-bundle", flag.ExitOnError)
	url := fs.String("url", mcp.DefaultURL, "MCP address of the PBX that the extension suggests")
	out := fs.String("o", "capypbx.mcpb", "file to write")
	_ = fs.Parse(args)
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	f, err := os.Create(*out)
	if err != nil {
		fail(err)
	}
	if err := errors.Join(mcp.WriteBundle(f, exe, *url, app.Version), f.Close()); err != nil {
		fail(err)
	}
	fmt.Println(*out)
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	// On Windows the window would otherwise close immediately after a double click.
	if os.Getenv("TFA_NO_PAUSE") == "" && len(os.Args) == 1 {
		fmt.Fprintln(os.Stderr, "\nPress Enter to exit …")
		fmt.Scanln()
	}
	os.Exit(1)
}
