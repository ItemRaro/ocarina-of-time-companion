// Package tray puts the companion in the system tray.
package tray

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

	"shiva.ddns.net/aerona-bot/oot-companion/internal/config"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/engine"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/launcher"
)

//go:embed tray.png
var trayIcon []byte

// Tray: the icon and its menu.
type Tray struct {
	URL      func() string // the page (it can move when the settings change the port)
	Engine   *engine.Engine
	Launcher *launcher.Launcher
	Config   *config.Store
	Stop     func() // stops the web server before the process ends
}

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

// LocalURL: the page's address on this machine.
func LocalURL(listenAddr string) string {
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "http://" + listenAddr
	}
	return "http://127.0.0.1:" + port
}

// Run blocks until "Stop" is chosen in the menu (or Quit is called).
func (t *Tray) Run() {
	systray.Run(t.ready, func() {
		if t.Stop != nil {
			t.Stop()
		}
	})
}

func (t *Tray) ready() {
	systray.SetIcon(trayIcon)
	systray.SetTitle("OoT Companion")
	systray.SetTooltip("OoT Companion")
	open := systray.AddMenuItem("Abrir o companion", "Abre a página no navegador")
	launch := systray.AddMenuItem("Iniciar o jogo", "Abre o Hookshot pelo companion (para ler a memória)")
	settings := systray.AddMenuItem("Configurações", "Jogo, IP, porta e intervalo de leitura")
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
			s := t.Engine.Snapshot()
			text := trayStatus(s)
			status.SetTitle(text)
			systray.SetTooltip("OoT Companion: " + text)
			if s.Live.PID != 0 || t.Config.Get().GamePath == "" {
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
			case <-settings.ClickedCh:
				OpenBrowser(t.URL() + "/#settings")
			case <-launch.ClickedCh:
				c := t.Config.Get()
				if err := t.Launcher.Launch(c.GamePath, c.GamePrefix); err != nil {
					log.Printf("can't start the game: %v", err)
				} else {
					t.Engine.Poke()
				}
			case <-readNow.ClickedCh:
				t.Engine.ReadNow()
			case <-quit.ClickedCh:
				systray.Quit()
				return
			case <-tick.C:
			}
		}
	}()
}

func trayStatus(s engine.Snapshot) string {
	if s.Source == "" {
		return "iniciando…" // no state published yet
	}
	src := map[string]string{"live": "ao vivo", "save": "pelo save", "none": "sem save"}[s.Source]
	if src == "" {
		src = s.Source
	}
	return fmt.Sprintf("%s · %g corações · %d Skulltulas · %.1f%%", src, s.Summary.Hearts, s.Summary.Tokens, s.Summary.Percent)
}

func (t *Tray) openPage() { OpenBrowser(t.URL()) }

// OpenBrowser: url in the desktop's browser (xdg-open).
func OpenBrowser(url string) {
	cmd := exec.Command("xdg-open", url)
	if err := cmd.Start(); err != nil {
		log.Printf("opening %s: %v", url, err)
		return
	}
	go func() { _ = cmd.Wait() }() // xdg-open's own exit status says nothing useful
}
