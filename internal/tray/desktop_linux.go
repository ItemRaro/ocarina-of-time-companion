//go:build linux

package tray

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

// Available: a desktop session bus to put an icon on.
func Available() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		return true
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "bus")); err == nil {
			return true
		}
	}
	return false
}

// OpenBrowser: url in the desktop's browser (xdg-open).
func OpenBrowser(url string) {
	cmd := exec.Command("xdg-open", url)
	if err := cmd.Start(); err != nil {
		log.Printf("opening %s: %v", url, err)
		return
	}
	go func() { _ = cmd.Wait() }() // xdg-open's own exit status says nothing useful
}

func icon() []byte { return trayIcon }
