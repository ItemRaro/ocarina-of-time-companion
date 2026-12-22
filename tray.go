package main

// The tray icon (StatusNotifierItem over the session D-Bus, through
// fyne.io/systray: pure Go, no cgo): open the page, start the game, read now,
// stop the companion. Left click opens the page. Without a session bus (a
// server, ssh) the companion just runs without it.

import (
	_ "embed"
	"fmt"
	_ "image/png" // the tray decodes the icon
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"fyne.io/systray"
)

//go:embed assets/tray.png
var trayIcon []byte

type Tray struct {
	url      string
	engine   *Engine
	launcher *Launcher
	cfg      *ConfigStore
	stop     func() // stops the web server before the process ends
}

// trayAvailable: a desktop session bus to put an icon on.
func trayAvailable() bool {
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

// localURL: the page's address on this machine.
func localURL(listenAddr string) string {
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "http://" + listenAddr
	}
	return "http://127.0.0.1:" + port
}

// Run blocks until "Stop" is chosen in the menu (or Quit is called).
func (t *Tray) Run() {
	systray.Run(t.ready, func() {
		if t.stop != nil {
			t.stop()
		}
	})
}

func (t *Tray) ready() {
	systray.SetIcon(trayIcon)
	systray.SetTitle("OoT Companion")
	systray.SetTooltip("OoT Companion")
	open := systray.AddMenuItem("Abrir o companion", "Abre a página no navegador")
	launch := systray.AddMenuItem("Abrir o jogo", "Abre o Hookshot pelo companion (para ler a memória)")
	readNow := systray.AddMenuItem("Ler a memória agora", "Lê o progresso do jogo agora")
	status := systray.AddMenuItem("…", "")
	status.Disable()
	systray.AddSeparator()
	quit := systray.AddMenuItem("Parar o companion", "Fecha o companion (o jogo continua aberto)")
	systray.SetOnTapped(t.openPage)

	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			s := t.engine.Snapshot()
			text := trayStatus(s)
			status.SetTitle(text)
			systray.SetTooltip("OoT Companion: " + text)
			if s.Live.PID != 0 || t.cfg.Get().GamePath == "" {
				launch.Disable()
			} else {
				launch.Enable()
			}
			if s.Live.PID == 0 {
				readNow.Disable()
			} else {
				readNow.Enable()
			}
			select {
			case <-open.ClickedCh:
				t.openPage()
			case <-launch.ClickedCh:
				c := t.cfg.Get()
				if err := t.launcher.Launch(c.GamePath, c.GamePrefix); err != nil {
					log.Printf("can't start the game: %v", err)
				} else {
					t.engine.Poke()
				}
			case <-readNow.ClickedCh:
				t.engine.ReadNow()
			case <-quit.ClickedCh:
				systray.Quit()
				return
			case <-tick.C:
			}
		}
	}()
}

func trayStatus(s Snapshot) string {
	src := map[string]string{"live": "ao vivo", "save": "pelo save", "none": "sem save"}[s.Source]
	if src == "" {
		src = s.Source
	}
	return fmt.Sprintf("%s · %g corações · %d Skulltulas · %.1f%%", src, s.Summary.Hearts, s.Summary.Tokens, s.Summary.Percent)
}

func (t *Tray) openPage() {
	cmd := exec.Command("xdg-open", t.url)
	if err := cmd.Start(); err != nil {
		log.Printf("opening %s: %v", t.url, err)
		return
	}
	go func() { _ = cmd.Wait() }() // xdg-open's own exit status says nothing useful
}
