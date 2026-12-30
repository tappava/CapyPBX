// Command licenses collects the licence texts of everything that is compiled
// into the released programs. The result belongs into every package:
//
//	go run ./tools/licenses > THIRD-PARTY-LICENSES.txt
//
// Run it after every change of a dependency; a test compares the file.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type module struct{ path, version, dir string }

// platforms are the systems the build scripts produce programs for.
var platforms = []string{"windows/amd64", "linux/amd64", "linux/arm64", "darwin/arm64"}

// Licence files next to the code. Patent grants and third-party notices count too.
var licenceFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|patents)`)

// skip are files that are about parts that are not in the program.
var skip = map[string]string{
	"modernc.org/memory/LICENSE-LOGO":         "the logo",
	"modernc.org/sqlite/LICENSE-SQLITE_VEC":   "package vec is not used",
	"modernc.org/sqlite/LICENSE-3RD-PARTY.md": "an overview of modules listed here one by one, plus test and build tools",
}

// notes are added where a licence file alone is not complete.
var notes = map[string]string{
	"github.com/pion/rtp": "Copyright 2026 The Pion community <https://pion.ly> (from the source files)",
}

func main() {
	text, err := collect()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Stdout.WriteString(text)
}

// modules lists the modules compiled into the program on any platform.
func modules() ([]module, error) {
	found := map[string]module{}
	for _, p := range platforms {
		goos, goarch, _ := strings.Cut(p, "/")
		cmd := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", "capypbx/cmd/capypbx")
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list for %s: %w", p, err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			if f := strings.Split(strings.TrimSpace(line), "\t"); len(f) == 3 {
				found[f[0]] = module{f[0], f[1], f[2]}
			}
		}
	}
	list := make([]module, 0, len(found))
	for _, m := range found {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].path < list[j].path })
	return list, nil
}

func collect() (string, error) {
	mods, err := modules()
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	line := strings.Repeat("=", 78)
	sb.WriteString("Third-party software in CapyPBX\n\n" +
		"CapyPBX itself is under the MIT License, see the file LICENSE. The program\n" +
		"contains the following software of others, under the licences printed below.\n\n" +
		"Generated with: go run ./tools/licenses > THIRD-PARTY-LICENSES.txt\n\n")
	sb.WriteString("  Go standard library and runtime\n")
	for _, m := range mods {
		fmt.Fprintf(&sb, "  %s %s\n", m.path, m.version)
	}
	sb.WriteString("\nVoice prompts: AI-generated speech. The programs and models that made it are not\n" +
		"part of this program. German: Qwen3-TTS, Apache License 2.0, with a voice designed\n" +
		"from a text description. English: Piper with the voice \"cori\" (high), LibriVox\n" +
		"recordings, public domain.\n")

	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return "", err
	}
	root := strings.TrimSpace(string(goroot))
	if err := section(&sb, line, module{"Go standard library and runtime", "", root}); err != nil {
		return "", err
	}
	for _, m := range mods {
		if err := section(&sb, line, m); err != nil {
			return "", err
		}
	}
	return sb.String(), nil
}

// section writes all licence files of a module. A module without one is an error.
func section(sb *strings.Builder, line string, m module) error {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return err
	}
	fmt.Fprintf(sb, "\n%s\n%s\n%s\n", line, strings.TrimSpace(m.path+" "+m.version), line)
	if n := notes[m.path]; n != "" {
		fmt.Fprintf(sb, "\n%s\n", n)
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() || !licenceFile.MatchString(e.Name()) || strings.HasSuffix(e.Name(), ".go") || skip[m.path+"/"+e.Name()] != "" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(m.dir, e.Name()))
		if err != nil {
			return err
		}
		fmt.Fprintf(sb, "\n--- %s ---\n\n%s\n", e.Name(), strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n")))
		n++
	}
	if n == 0 {
		return fmt.Errorf("%s has no licence file: do not ship it before this is clear", m.path)
	}
	return nil
}
