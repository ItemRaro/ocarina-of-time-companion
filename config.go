package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Config is kept in ~/.config/oot-companion/config.json. The page's settings
// write it; flags given on the command line win for that run.
type Config struct {
	GamePath string   `json:"gamePath"`   // Hookshot's game folder or binary
	SaveDir  string   `json:"saveDir"`    // empty: found automatically
	Listen   string   `json:"listen"`     // 127.0.0.1:8787; 0.0.0.0:8787 for the local network
	Hints    []uint64 `json:"tableHints"` // where the progress tables were last found
}

type ConfigStore struct {
	mu   sync.Mutex
	c    Config
	path string
}

func configDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "oot-companion")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "oot-companion")
}

func LoadConfig(path string) *ConfigStore {
	s := &ConfigStore{c: Config{Listen: "127.0.0.1:8787"}, path: path}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &s.c)
	}
	return s
}

// Get: a copy, safe to read anywhere.
func (s *ConfigStore) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.c
	c.Hints = append([]uint64(nil), s.c.Hints...)
	return c
}

func (s *ConfigStore) Update(f func(*Config)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.c)
}

func (s *ConfigStore) Save() error {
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
