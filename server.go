package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

type Server struct {
	engine        *Engine
	cfg           *ConfigStore
	launcher      *Launcher
	manual        *ManualStore
	remoteControl bool // let other machines launch the game and change settings
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("POST /api/manual", s.setManual)
	mux.HandleFunc("POST /api/launch", s.local(s.launch))
	mux.HandleFunc("GET /api/config", s.getConfig)
	mux.HandleFunc("POST /api/config", s.local(s.setConfig))
	return mux
}

// local: control actions only from this machine, unless -remote-control.
func (s *Server) local(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip := net.ParseIP(host); !s.remoteControl && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "only from the computer running the companion (start it with -remote-control to allow it)", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (s *Server) state(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(s.engine.Current())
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
	ch, first := s.engine.Subscribe()
	defer s.engine.Unsubscribe(ch)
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
	if err := s.manual.Set(req.ID, req.Done); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.engine.Poke()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) launch(w http.ResponseWriter, _ *http.Request) {
	if err := s.launcher.Launch(s.cfg.Get().GamePath); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log.Printf("game started")
	s.engine.Poke()
	w.WriteHeader(http.StatusNoContent)
}

type configView struct {
	GamePath   string `json:"gamePath"`
	SaveDir    string `json:"saveDir"`
	FoundSaves string `json:"foundSaves"`
	Program    string `json:"program"`
	ProgramErr string `json:"programError,omitempty"`
	CanControl bool   `json:"canControl"`
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	v := configView{GamePath: c.GamePath, SaveDir: c.SaveDir, FoundSaves: autoSaveDir(c.GamePath)}
	if p, err := ResolveGame(c.GamePath); err == nil {
		v.Program = p
	} else if c.GamePath != "" {
		v.ProgramErr = err.Error()
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	v.CanControl = s.remoteControl || (ip != nil && ip.IsLoopback())
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) setConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GamePath *string `json:"gamePath"`
		SaveDir  *string `json:"saveDir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.GamePath != nil && *req.GamePath != "" {
		if _, err := ResolveGame(strings.TrimSpace(*req.GamePath)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	s.cfg.Update(func(c *Config) {
		if req.GamePath != nil {
			c.GamePath = strings.TrimSpace(*req.GamePath)
		}
		if req.SaveDir != nil {
			c.SaveDir = strings.TrimSpace(*req.SaveDir)
		}
	})
	if err := s.cfg.Save(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.engine.Poke()
	s.getConfig(w, r)
}
