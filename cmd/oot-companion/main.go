// Command oot-companion is a second-screen 100% tracker for the Ocarina of
// Time remake (Switch 2) played through Hookshot, in the browser. It reads
// the save files, and the running game's memory when it started the game.
// It never writes to the game or its saves.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/checklist"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/config"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/engine"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/launcher"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/server"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/store"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/tray"
)

// version: set at build time from VERSION (build.sh, -X main.version).
var version = "dev"

func main() {
	configPath := flag.String("config", filepath.Join(config.Dir(), "config.json"), "config file")
	game := flag.String("game", "", "Hookshot's game folder or binary (saved for next time)")
	saves := flag.String("saves", "", "save folder holding slot_* (default: found automatically)")
	listen := flag.String("listen", "", "address to serve the page on (default 127.0.0.1:8787; 0.0.0.0:8787 for the local network)")
	lan := flag.Bool("lan", false, "serve on the local network too (same as -listen 0.0.0.0:<port>)")
	launch := flag.Bool("launch", false, "start the game right away")
	prefix := flag.String("prefix", "", `put wrappers or variables in front of the game, e.g. "game-performance" or "MANGOHUD=1 gamemoderun" (%command% = the game; saved for next time; "-" clears it)`)
	every := flag.String("every", "", "how often to read the game's memory: 1s (default, near real time), 30s, 5m… (saved for next time)")
	remoteControl := flag.Bool("remote-control", false, "let other machines start the game and change settings (ticking rows is always allowed)")
	noTray := flag.Bool("no-tray", false, "don't put an icon in the system tray")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *showVersion {
		fmt.Println("oot-companion", version)
		return
	}

	if _, err := config.ParseEvery(*every); err != nil {
		log.Fatal(err)
	}
	cfg := config.Load(*configPath)
	cfg.Update(func(c *config.Config) {
		if *every != "" {
			c.LiveEvery = *every
		}
		if *prefix == "-" {
			c.GamePrefix = ""
		} else if *prefix != "" {
			c.GamePrefix = *prefix
		}
		if *game != "" {
			c.GamePath = *game
		}
		if *saves != "" {
			c.SaveDir = *saves
		}
		if *listen != "" {
			c.Listen = *listen
		}
	})
	if *game != "" || *saves != "" || *listen != "" || *every != "" || *prefix != "" {
		if err := cfg.Save(); err != nil {
			log.Printf("saving %s: %v", *configPath, err)
		}
	}
	addr := cfg.Get().Listen
	if *lan {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			port = "8787"
		}
		addr = net.JoinHostPort("0.0.0.0", port)
	}

	cl, err := checklist.Load()
	if err != nil {
		log.Fatal(err)
	}
	stateDir := filepath.Dir(*configPath)
	manual := store.OpenManual(filepath.Join(stateDir, "manual.json"))
	media := store.OpenMedia(filepath.Join(stateDir, "media.json"))
	lnc := launcher.New(filepath.Join(stateDir, "game.log"))
	engine.Version = version
	eng := engine.New(cfg, cl, manual, lnc)
	go eng.Run()

	if *launch {
		if err := lnc.Launch(cfg.Get().GamePath, cfg.Get().GamePrefix); err != nil {
			log.Printf("can't start the game: %v", err)
		}
	}

	srv := &server.Server{Engine: eng, Config: cfg, Launcher: lnc, Manual: manual, Media: media,
		Checklist: cl, StateDir: stateDir, RemoteControl: *remoteControl}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("oot-companion %s: open http://%s", version, browseAddr(ln.Addr().String()))
	httpServer := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	serve := func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if *noTray || !tray.Available() {
		if !*noTray {
			log.Printf("no desktop session bus: running without the tray icon")
		}
		serve()
		return
	}
	go serve()
	t := &tray.Tray{URL: tray.LocalURL(ln.Addr().String()), Engine: eng, Launcher: lnc, Config: cfg,
		Stop: func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := httpServer.Shutdown(ctx); err != nil {
				log.Printf("stopping the page: %v", err)
			}
		}}
	t.Run()
	log.Printf("stopped from the tray")
}

// browseAddr: an address to type in a browser ("0.0.0.0" isn't one).
func browseAddr(a string) string {
	host, port, err := net.SplitHostPort(a)
	if err != nil || (host != "0.0.0.0" && host != "::") {
		return a
	}
	if ifaces, err := net.InterfaceAddrs(); err == nil {
		for _, ia := range ifaces {
			if n, ok := ia.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
				return net.JoinHostPort(n.IP.String(), port)
			}
		}
	}
	return net.JoinHostPort("localhost", port)
}
