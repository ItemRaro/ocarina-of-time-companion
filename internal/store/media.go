package store

// Videos and pictures the player attached to a row ("how to get there"),
// kept in ~/.config/oot-companion/media.json and shown in the row's window.
// Only links are stored: the page embeds YouTube links and shows pictures.

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const maxMediaPerRow = 12

type MediaStore struct {
	mu   sync.Mutex
	path string
	data map[string][]string
}

func OpenMedia(path string) *MediaStore {
	m := &MediaStore{path: path, data: map[string][]string{}}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &m.data)
	}
	return m
}

func (m *MediaStore) JSON() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, _ := json.Marshal(m.data)
	return b
}

// CleanMediaURL: an http(s) link, or an error saying why not.
func CleanMediaURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("not a link (http:// or https://)")
	}
	if len(raw) > 2000 {
		return "", errors.New("link too long")
	}
	return u.String(), nil
}

func (m *MediaStore) Add(id, link string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if slices.Contains(m.data[id], link) {
		return nil
	}
	if len(m.data[id]) >= maxMediaPerRow {
		return errors.New("too many links on this row")
	}
	m.data[id] = append(m.data[id], link)
	return m.saveLocked()
}

func (m *MediaStore) Remove(id, link string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[id] = slices.DeleteFunc(m.data[id], func(s string) bool { return s == link })
	if len(m.data[id]) == 0 {
		delete(m.data, id)
	}
	return m.saveLocked()
}

func (m *MediaStore) saveLocked() error {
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
