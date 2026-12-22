//go:build windows

package tray

import (
	"encoding/binary"
	"log"
	"os/exec"
)

// Available: Windows always has a notification area.
func Available() bool { return true }

// OpenBrowser: url in the default browser.
func OpenBrowser(url string) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err != nil {
		log.Printf("opening %s: %v", url, err)
		return
	}
	go func() { _ = cmd.Wait() }()
}

// icon: the Windows tray wants an .ico; one holding the PNG as it is
// (Vista and later read PNG-compressed icons).
func icon() []byte { return pngToICO(trayIcon) }

func pngToICO(png []byte) []byte {
	ico := make([]byte, 6+16, 6+16+len(png))
	le := binary.LittleEndian
	le.PutUint16(ico[2:], 1) // type: icon
	le.PutUint16(ico[4:], 1) // one image
	// width/height 0 = 256
	le.PutUint16(ico[6+4:], 1)  // planes
	le.PutUint16(ico[6+6:], 32) // bits per pixel
	le.PutUint32(ico[6+8:], uint32(len(png)))
	le.PutUint32(ico[6+12:], 6+16)
	return append(ico, png...)
}
