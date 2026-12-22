// Package server serves the page and its JSON/SSE API.
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/checklist"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/config"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/engine"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/launcher"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/store"
	"shiva.ddns.net/aerona-bot/oot-companion/web"
)

// Server: the page and its API.
type Server struct {
	Engine        *engine.Engine
	Config        *config.Store
	Launcher      *launcher.Launcher
	Manual        *store.ManualStore
	Media         *store.MediaStore
	Checklist     *checklist.Checklist
	StateDir      string // the player's own translation fixes live here too
	RemoteControl bool   // let other machines launch the game and change settings
	Front         *Front // where the page is served; moved when the IP/port change

	firstRun atomic.Bool
}

// SetFirstRun: no config file yet; the page opens the settings first.
func (s *Server) SetFirstRun(on bool) { s.firstRun.Store(on) }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web.FS))
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("POST /api/manual", s.setManual)
	mux.HandleFunc("GET /api/catalog", s.catalog)
	mux.HandleFunc("POST /api/refresh", s.refresh)
	mux.HandleFunc("GET /api/media", s.getMedia)
	mux.HandleFunc("POST /api/media", s.setMedia)
	mux.HandleFunc("GET /i18n/{file}", s.translation)
	mux.HandleFunc("POST /api/launch", s.local(s.launch))
	mux.HandleFunc("GET /api/config", s.getConfig)
	mux.HandleFunc("POST /api/config", s.local(s.setConfig))
	return mux
}

// sendJSON: a JSON reply. A failed write means the page went away; logged.
func sendJSON(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	if _, err := w.Write(b); err != nil {
		log.Printf("reply: %v", err)
	}
}

// local: control actions only from this machine, unless -remote-control.
func (s *Server) local(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip := net.ParseIP(host); !s.RemoteControl && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "only from the computer running the companion (start it with -remote-control to allow it)", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (s *Server) state(w http.ResponseWriter, _ *http.Request) {
	sendJSON(w, s.Engine.Current())
}

// events: Server-Sent Events, one "state" message per change.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch, first := s.Engine.Subscribe()
	defer s.Engine.Unsubscribe(ch)
	send := func(b []byte) bool {
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if first != nil && !send(first) {
		return
	}
	keepAlive := time.NewTicker(20 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			if !send(b) {
				return
			}
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) setManual(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		Done bool   `json:"done"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || !strings.Contains(req.ID, ".") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := s.Manual.Set(req.ID, req.Done); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.Engine.Poke()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) launch(w http.ResponseWriter, _ *http.Request) {
	if err := s.Launcher.Launch(s.Config.Get().GamePath, s.Config.Get().GamePrefix); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log.Printf("game started")
	s.Engine.Poke()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) catalog(w http.ResponseWriter, _ *http.Request) {
	colors := checklist.AreaColors()
	sendJSON(w, fmt.Appendf(nil, `{"categories":%s,"labels":%s,"areaColors":%s,"version":%q}`, s.Checklist.CatalogJSON, s.Checklist.LabelsJSON, colors, engine.Version))
}

// refresh: read the game's memory now (read-only, so any page may ask).
func (s *Server) refresh(w http.ResponseWriter, _ *http.Request) {
	s.Engine.ReadNow()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getMedia(w http.ResponseWriter, _ *http.Request) {
	sendJSON(w, s.Media.JSON())
}

func (s *Server) setMedia(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     string `json:"id"`
		URL    string `json:"url"`
		Remove bool   `json:"remove"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil || !strings.Contains(req.ID, ".") || len(req.ID) > 120 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var err error
	if req.Remove {
		err = s.Media.Remove(req.ID, req.URL)
	} else {
		var link string
		if link, err = store.CleanMediaURL(req.URL); err == nil {
			err = s.Media.Add(req.ID, link)
		}
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.getMedia(w, r)
}

// translation: the page's texts in one language (web/i18n/<lang>.json), with
// the player's own fixes from <config dir>/<lang>.json on top, so the names
// can be made to match the game's.
func (s *Server) translation(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	if !langFile.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	base, err := web.FS.ReadFile("i18n/" + file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	out := base
	if own, err := os.ReadFile(filepath.Join(s.StateDir, file)); err == nil && s.StateDir != "" {
		var a, b map[string]any
		if json.Unmarshal(base, &a) == nil && json.Unmarshal(own, &b) == nil {
			out, _ = json.Marshal(mergeJSON(a, b))
		} else {
			log.Printf("%s: not valid JSON, ignored", filepath.Join(s.StateDir, file))
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	sendJSON(w, out)
}

var langFile = regexp.MustCompile(`^[a-zA-Z]{2}(-[a-zA-Z]{2})?\.json$`)

func mergeJSON(a, b map[string]any) map[string]any {
	for k, v := range b {
		if bm, ok := v.(map[string]any); ok {
			if am, ok := a[k].(map[string]any); ok {
				a[k] = mergeJSON(am, bm)
				continue
			}
		}
		a[k] = v
	}
	return a
}

type configView struct {
	GamePath   string `json:"gamePath"`
	SaveDir    string `json:"saveDir"`
	LiveEvery  string `json:"liveEvery"`
	GamePrefix string `json:"gamePrefix"`
	ListenHost string `json:"listenHost"`
	ListenPort int    `json:"listenPort"`
	FirstRun   bool   `json:"firstRun"`
	FoundSaves string `json:"foundSaves"`
	Program    string `json:"program"`
	ProgramErr string `json:"programError,omitempty"`
	CanControl bool   `json:"canControl"`
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	c := s.Config.Get()
	v := configView{GamePath: c.GamePath, SaveDir: c.SaveDir, LiveEvery: c.Every().String(), GamePrefix: c.GamePrefix,
		FirstRun: s.firstRun.Load()}
	listen := c.Listen
	if s.Front != nil && s.Front.Addr() != "" {
		listen = s.Front.Addr()
	}
	if h, p, err := net.SplitHostPort(listen); err == nil {
		v.ListenHost = h
		v.ListenPort, _ = strconv.Atoi(p)
	}
	// the folder actually followed, and only if it has saves in it
	found := engine.AutoSaveDir(c.GamePath)
	if c.SaveDir != "" {
		found = engine.ResolveSaveDir(c.SaveDir)
	}
	if engine.HasSaves(found) {
		v.FoundSaves = found
	}
	if p, err := launcher.ResolveGame(c.GamePath); err == nil {
		v.Program = p
		if _, err := launcher.GameCommand(p, c.GamePrefix); err != nil {
			v.ProgramErr = err.Error()
		} else if c.GamePrefix != "" {
			v.Program = c.GamePrefix + " " + p
		}
	} else if c.GamePath != "" {
		v.ProgramErr = err.Error()
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	v.CanControl = s.RemoteControl || (ip != nil && ip.IsLoopback())
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sendJSON(w, b)
}

func (s *Server) setConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GamePath   *string `json:"gamePath"`
		SaveDir    *string `json:"saveDir"`
		LiveEvery  *string `json:"liveEvery"`
		GamePrefix *string `json:"gamePrefix"`
		ListenHost *string `json:"listenHost"`
		ListenPort *int    `json:"listenPort"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.GamePath != nil && *req.GamePath != "" {
		if _, err := launcher.ResolveGame(strings.TrimSpace(*req.GamePath)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if req.GamePrefix != nil {
		if _, err := launcher.GameCommand("/bin/true", *req.GamePrefix); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if req.LiveEvery != nil {
		if _, err := config.ParseEvery(*req.LiveEvery); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	listen := ""
	if req.ListenHost != nil || req.ListenPort != nil {
		host, port, _ := net.SplitHostPort(s.Config.Get().Listen)
		if s.Front != nil && s.Front.Addr() != "" {
			host, port, _ = net.SplitHostPort(s.Front.Addr())
		}
		if req.ListenHost != nil {
			host = strings.TrimSpace(*req.ListenHost)
		}
		if req.ListenPort != nil {
			port = strconv.Itoa(*req.ListenPort)
		}
		addr, err := checkListen(host, port)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Front != nil && addr != s.Front.Addr() {
			if err := s.Front.Move(addr); err != nil {
				http.Error(w, "can't serve the page there: "+err.Error(), http.StatusBadRequest)
				return
			}
			log.Printf("the page moved to http://%s", addr)
		}
		listen = addr
	}
	s.Config.Update(func(c *config.Config) {
		if listen != "" {
			c.Listen = listen
		}
		if req.LiveEvery != nil {
			c.LiveEvery = strings.TrimSpace(*req.LiveEvery)
		}
		if req.GamePrefix != nil {
			c.GamePrefix = strings.TrimSpace(*req.GamePrefix)
		}
		if req.GamePath != nil {
			c.GamePath = strings.TrimSpace(*req.GamePath)
		}
		if req.SaveDir != nil {
			c.SaveDir = strings.TrimSpace(*req.SaveDir)
		}
	})
	if err := s.Config.Save(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.firstRun.Store(false)
	if req.LiveEvery != nil {
		s.Engine.ReadNow() // read now, then at the new pace
	} else {
		s.Engine.Poke()
	}
	s.getConfig(w, r)
}

// checkListen: host must be an IP address (or localhost), port 1-65535.
func checkListen(host, port string) (string, error) {
	if host == "" {
		host = "127.0.0.1"
	}
	if host != "localhost" && net.ParseIP(host) == nil {
		return "", fmt.Errorf("%q is not an IP address (127.0.0.1 = only this computer, 0.0.0.0 = the local network)", host)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("port %q must be a number from 1 to 65535", port)
	}
	return net.JoinHostPort(host, port), nil
}
