//go:build !windows

package platform

import (
	"os/exec"
	"runtime"
)

// OpenBrowser opens the web UI in the default browser.
func OpenBrowser(url string) {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	_ = exec.Command(cmd, url).Start()
}
