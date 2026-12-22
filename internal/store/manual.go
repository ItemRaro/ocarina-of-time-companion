// Package store keeps what the player adds by hand: ticked rows and
// attached videos/pictures.
package store

// Hand ticks (rows the game can't be read for), shared by every browser and
// kept in manual.json.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type ManualStore struct {
	mu   sync.Mutex
	path string
	data map[string]bool
}

func OpenManual(path string) *ManualStore {
	m := &ManualStore{path: path, data: map[string]bool{}}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &m.data)
	}
	return m
}

func (m *ManualStore) Snapshot() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]bool, len(m.data))
	for k, v := range m.data {
		out[k] = v
	}
	return out
}

func (m *ManualStore) Set(id string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if on {
		m.data[id] = true
	} else {
		delete(m.data, id)
	}
	b, _ := json.MarshalIndent(m.data, "", "  ")
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}
