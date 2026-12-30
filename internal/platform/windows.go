//go:build windows

package platform

import "os/exec"

// OpenBrowser opens the web UI in the default browser.
func OpenBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
