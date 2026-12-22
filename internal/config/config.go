// Package config is ~/.config/oot-companion/config.json.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config is kept in ~/.config/oot-companion/config.json. The page's settings
// write it; flags given on the command line win for that run.
type Config struct {
	GamePath string   `json:"gamePath"`   // Hookshot's game folder or binary
	SaveDir  string   `json:"saveDir"`    // empty: found automatically
	Listen   string   `json:"listen"`     // 127.0.0.1:8787; 0.0.0.0:8787 for the local network
	Hints    []uint64 `json:"tableHints"` // where the progress tables were last found
	// GamePrefix: wrappers/variables in front of the game ("game-performance")
	GamePrefix string `json:"gamePrefix,omitempty"`
	// LiveEvery: how often the game's memory is read, e.g. "1s", "30s", "5m"
	LiveEvery string `json:"liveEvery,omitempty"`
}

const (
	// Reading is a read-only copy of the progress tables (at most a few MB)
	// through /proc/<pid>/mem: the game is never stopped or attached to, so
	// near real time costs it nothing noticeable.
	defaultLiveEvery = time.Second
	minLiveEvery     = 500 * time.Millisecond
)

// Every: the time between two reads of the game's memory.
func (c Config) Every() time.Duration {
	d, err := ParseEvery(c.LiveEvery)
	if err != nil || d == 0 {
		return defaultLiveEvery
	}
	return d
}

// ParseEvery: "5m", "90s", "1h" or a bare number of minutes ("5"); "" is the default.
func ParseEvery(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		s = fmt.Sprintf("%gm", n)
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("bad interval %q (use 5m, 30s, 1h)", s)
	}
	if d < minLiveEvery {
		return 0, fmt.Errorf("interval %s is too short (at least %s)", d, minLiveEvery)
	}
	return d, nil
}

type Store struct {
	mu      sync.Mutex
	c       Config
	path    string
	existed bool
}

func Dir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "oot-companion")
	}
	if runtime.GOOS == "windows" {
		if d, err := os.UserConfigDir(); err == nil { // %AppData%
			return filepath.Join(d, "oot-companion")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "oot-companion")
}

func Load(path string) *Store {
	s := &Store{c: Config{Listen: "127.0.0.1:8787"}, path: path}
	if b, err := os.ReadFile(path); err == nil {
		s.existed = true
		_ = json.Unmarshal(b, &s.c)
	}
	return s
}

// Existed: the config file was there when loaded (false on the first run).
func (s *Store) Existed() bool { return s.existed }

// Get: a copy, safe to read anywhere.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.c
	c.Hints = append([]uint64(nil), s.c.Hints...)
	return c
}

func (s *Store) Update(f func(*Config)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.c)
}

func (s *Store) Save() error {
	s.mu.Lock()
	b, err := json.MarshalIndent(s.c, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
