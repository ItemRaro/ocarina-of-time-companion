package engine

// Following the newest save.

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
)

func (e *Engine) saveDir() string {
	c := e.cfg.Get()
	if c.SaveDir != "" {
		return ResolveSaveDir(c.SaveDir)
	}
	return AutoSaveDir(c.GamePath)
}

// ResolveSaveDir: the folder holding slot_* for a save folder as typed:
// "~" and $VARS expanded, and Hookshot's save root (holding one folder per
// user id) taken down to the user folder written last.
func ResolveSaveDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = home + dir[1:]
		}
	}
	dir = filepath.Clean(os.ExpandEnv(dir))
	if _, t := newestSlot(dir); !t.IsZero() {
		return dir
	}
	if user, _ := newestUserDir(dir); user != "" {
		return user
	}
	return dir
}

// HasSaves: dir holds at least one slot_*/progress.sav.
func HasSaves(dir string) bool {
	_, t := newestSlot(dir)
	return !t.IsZero()
}

// newestUserDir: in a save root, the user folder whose slots were written last.
func newestUserDir(root string) (string, time.Time) {
	var best string
	var bestTime time.Time
	users, _ := os.ReadDir(root)
	for _, u := range users {
		if !u.IsDir() {
			continue
		}
		dir := filepath.Join(root, u.Name())
		if _, t := newestSlot(dir); !t.IsZero() && t.After(bestTime) {
			best, bestTime = dir, t
		}
	}
	return best, bestTime
}

func (e *Engine) followSave() bool {
	dir := e.saveDir()
	slot, mtime := newestSlot(dir)
	if slot == "" {
		if e.ref != nil {
			e.ref, e.slot = nil, ""
			return true
		}
		return false
	}
	if slot == e.slot && mtime.Equal(e.saveMtime) {
		return false
	}
	g, err := readSaveStable(filepath.Join(slot, "progress.sav"))
	if err != nil {
		log.Printf("save %s: %v", slot, err)
		return false
	}
	if e.ref != nil && slot == e.slot && e.tables == nil {
		e.recordChanges(e.ref, g, "")
	}
	e.slot, e.saveMtime, e.ref = slot, mtime, g
	if e.tables == nil {
		e.current = g
	}
	return true
}

func readSaveStable(path string) (*gamedata.GameData, error) {
	for attempt := 0; attempt < 5; attempt++ {
		before, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		after, err := os.Stat(path)
		if err == nil && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) && int64(len(b)) == after.Size() {
			return gamedata.ParseGameData(b)
		}
		time.Sleep(300 * time.Millisecond) // the game is still writing it
	}
	return nil, errors.New("the save kept changing while it was read")
}

// newestSlot: the slot_* folder whose progress.sav was written last.
func newestSlot(dir string) (string, time.Time) {
	if dir == "" {
		return "", time.Time{}
	}
	var best string
	var bestTime time.Time
	entries, _ := os.ReadDir(dir)
	for _, en := range entries {
		if !en.IsDir() || !strings.HasPrefix(en.Name(), "slot_") {
			continue
		}
		st, err := os.Stat(filepath.Join(dir, en.Name(), "progress.sav"))
		if err == nil && st.ModTime().After(bestTime) {
			best, bestTime = filepath.Join(dir, en.Name()), st.ModTime()
		}
	}
	return best, bestTime
}

// AutoSaveDir: Hookshot's user folder holding slot_* folders, newest first:
// ~/.local/share/hookshot/save/<id> on Linux, <game>/user/save/<id> next to
// the game, and Longshot's folders the same way.
func AutoSaveDir(gamePath string) string {
	var roots []string
	if data := os.Getenv("XDG_DATA_HOME"); data != "" {
		roots = append(roots, filepath.Join(data, "hookshot", "save"), filepath.Join(data, "longshot", "save"))
	}
	home, _ := os.UserHomeDir()
	for _, n := range []string{"hookshot", "Hookshot", "longshot", "Longshot"} {
		roots = append(roots, filepath.Join(home, ".local", "share", n, "save"))
	}
	if gamePath != "" {
		dir := gamePath
		if st, err := os.Stat(gamePath); err == nil && !st.IsDir() {
			dir = filepath.Dir(gamePath)
		}
		roots = append(roots, filepath.Join(dir, "user", "save"), filepath.Join(dir, "save"))
	}
	var best string
	var bestTime time.Time
	for _, root := range roots {
		if dir, t := newestUserDir(root); dir != "" && t.After(bestTime) {
			best, bestTime = dir, t
		}
	}
	return best
}
