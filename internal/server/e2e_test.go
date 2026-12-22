//go:build linux

package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/checklist"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/config"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/engine"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/launcher"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/live"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/store"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

// The end-to-end test starts this test binary as a fake game: with
// OOTC_FAKE_GAME set, it keeps the live tables of the JSON state in that file
// in its memory (updating them in place when the file changes) until killed.
func TestMain(m *testing.M) {
	if path := os.Getenv("OOTC_FAKE_GAME"); path != "" {
		testutil.RunFakeGame(path)
		return
	}
	os.Exit(m.Run())
}

// killTree: the launched game and everything it started.
func killTree(t *testing.T, pid int) {
	t.Helper()
	for _, p := range live.Descendants(pid) {
		if proc, err := os.FindProcess(p); err == nil {
			if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
				t.Logf("kill %d: %v", p, err)
			}
		}
	}
}

// waitFor: the engine's next snapshot that passes ok.
func waitFor(t *testing.T, e *engine.Engine, what string, ok func(engine.Snapshot) bool) engine.Snapshot {
	t.Helper()
	deadline := time.Now().Add(180 * time.Second) // -race makes the sweep ~10x slower
	var s engine.Snapshot
	for time.Now().Before(deadline) {
		e.Tick(false)
		s = engine.Snapshot{}
		_ = json.Unmarshal(e.Current(), &s)
		if ok(s) {
			return s
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; last: source=%s live=%+v", what, s.Source, s.Live)
	return s
}

func writeJSON(t *testing.T, path string, v any) {
	b, _ := json.Marshal(v)
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Must(t, os.Rename(path+".tmp", path))
}

func find(t *testing.T, cats []checklist.CategoryView, id string) (checklist.CategoryView, checklist.ItemView) {
	t.Helper()
	for _, c := range cats {
		for _, it := range c.Items {
			if it.ID == id {
				return c, it
			}
		}
	}
	t.Fatalf("no row %s", id)
	return checklist.CategoryView{}, checklist.ItemView{}
}

// The whole thing: the companion starts the "game" (this test binary as a fake
// game) and follows it live through /proc/<pid>/mem under Yama ptrace_scope 1,
// then falls back to the save when it closes. Also the HTTP API and SSE.
func TestEndToEnd(t *testing.T) {
	root := t.TempDir()
	save := testutil.CheckedSave()
	slot := filepath.Join(root, "save", "0123456789abcdef", "slot_00")
	testutil.Must(t, os.MkdirAll(slot, 0o755))
	testutil.Must(t, os.WriteFile(filepath.Join(slot, "progress.sav"), save.Encode(), 0o644))
	stateFile := filepath.Join(root, "live.json")
	writeJSON(t, stateFile, save)
	gameDir := filepath.Join(root, "game")
	testutil.Must(t, os.MkdirAll(gameDir, 0o755))
	self, _ := os.Executable()
	// Like an AppImage wrapper: a moment as a shell, then exec into the game
	// (the companion has to open the memory again after the exec).
	script := fmt.Sprintf("#!/bin/sh\nexport OOTC_FAKE_GAME=%q\ni=0; while [ $i -lt 400000 ]; do i=$((i+1)); done\nexec %q -test.run=^$\n", stateFile, self)
	testutil.Must(t, os.WriteFile(filepath.Join(gameDir, "hookshot"), []byte(script), 0o755))

	cfg := config.Load(filepath.Join(root, "config", "config.json"))
	cfg.Update(func(c *config.Config) {
		c.GamePath = gameDir
		c.SaveDir = filepath.Dir(slot)
		c.LiveEvery = "1h"
		c.GamePrefix = "OOTC_VIA_PREFIX=1" // through sh + env + exec, like a wrapper
	})
	cl, err := checklist.Load()
	if err != nil {
		t.Fatal(err)
	}
	manual := store.OpenManual(filepath.Join(root, "config", "manual.json"))
	lnc := launcher.New(filepath.Join(root, "game.log"))
	e := engine.New(cfg, cl, manual, lnc)

	s := waitFor(t, e, "the save", func(s engine.Snapshot) bool { return s.Source == "save" })
	if s.Live.State != "off" || s.Slot != "slot_00" || s.Stage != "LostWood_Child" {
		t.Fatalf("before the game: %+v", s.Live)
	}

	srv := httptest.NewServer((&Server{Engine: e, Config: cfg, Launcher: lnc, Manual: manual, Checklist: cl,
		Media: store.OpenMedia(filepath.Join(root, "config", "media.json")), StateDir: filepath.Join(root, "config")}).Handler())
	defer srv.Close()
	if r, err := http.Post(srv.URL+"/api/launch", "application/json", nil); err != nil || r.StatusCode != 204 {
		t.Fatalf("launch: %v %v", r, err)
	}
	defer func() {
		if pid, _ := lnc.Running(); pid != 0 {
			killTree(t, pid)
		}
	}()
	s = waitFor(t, e, "live", func(s engine.Snapshot) bool { return s.Live.State == "live" })
	if s.Source != "live" {
		t.Fatalf("live source: %+v", s)
	}
	if _, it := find(t, s.Categories, "heart_pieces.001"); it.Done {
		t.Fatal("heart piece done before it was picked up")
	}
	if s.Live.Every != 3600 || s.Live.Next-s.Live.Last != 3600_000 {
		t.Fatalf("read schedule: %+v", s.Live)
	}

	// Picked up in the game; the save doesn't know yet. Memory is read once an
	// hour here: not seen until the next read is due or asked for.
	save.Bools[gamedata.Murmur3(testutil.HeartPiece)] = true
	writeJSON(t, stateFile, save)
	time.Sleep(300 * time.Millisecond) // the fake game copies it into its memory
	for range 5 {
		e.Tick(false)
		time.Sleep(50 * time.Millisecond)
	}
	s = engine.Snapshot{}
	testutil.Must(t, json.Unmarshal(e.Current(), &s))
	if _, it := find(t, s.Categories, "heart_pieces.001"); it.Done {
		t.Fatal("memory read before it was due")
	}
	// "Read now" (the fake game may still be copying it under -race: ask again until seen)
	s = waitFor(t, e, "the live pickup", func(s engine.Snapshot) bool {
		_, it := find(t, s.Categories, "heart_pieces.001")
		if !it.Done {
			r, err := http.Post(srv.URL+"/api/refresh", "", nil)
			if err != nil || r.StatusCode != 204 {
				t.Fatalf("refresh: %v %v", r, err)
			}
			closeBody(t, r)
		}
		return it.Done
	})
	if s.Source != "live" || len(s.Changes) == 0 || !strings.Contains(s.Changes[0].Label, "Heart Pieces") {
		t.Fatalf("changes: %+v", s.Changes)
	}

	// The page: state, SSE, hand ticks
	r, _ := http.Get(srv.URL + "/api/state")
	var got engine.Snapshot
	testutil.Must(t, json.NewDecoder(r.Body).Decode(&got))
	closeBody(t, r)
	if got.Source != "live" {
		t.Fatalf("api/state: %+v", got.Live)
	}
	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(resp.Body).ReadString('\n')
	closeBody(t, resp)
	if !strings.HasPrefix(line, "data: {") {
		t.Fatalf("SSE: %q", line)
	}
	if r, _ := http.Post(srv.URL+"/api/manual", "application/json", strings.NewReader(`{"id":"grottos.zr_open","done":true}`)); r.StatusCode != 204 {
		t.Fatalf("manual: %d", r.StatusCode)
	}
	s = waitFor(t, e, "the hand tick", func(s engine.Snapshot) bool { _, it := find(t, s.Categories, "grottos.zr_open"); return it.Done })
	if b, _ := os.ReadFile(filepath.Join(root, "config", "manual.json")); !strings.Contains(string(b), "grottos.zr_open") {
		t.Fatal("hand tick not kept")
	}
	for _, path := range []string{"/", "/api/catalog", "/i18n/pt-BR.json", "/icons/heart_piece.svg", "/api/media"} {
		page, err := http.Get(srv.URL + path)
		if err != nil || page.StatusCode != 200 {
			t.Fatalf("GET %s: %v %v", path, page, err)
		}
		closeBody(t, page)
	}
	if r, _ := http.Post(srv.URL+"/api/media", "application/json", strings.NewReader(`{"id":"grottos.zr_open","url":"javascript:alert(1)"}`)); r.StatusCode != 400 {
		t.Fatalf("a script link was kept: %d", r.StatusCode)
	}
	if r, _ := http.Post(srv.URL+"/api/media", "application/json", strings.NewReader(`{"id":"grottos.zr_open","url":"https://youtu.be/abc?t=30"}`)); r.StatusCode != 200 {
		t.Fatalf("media: %d", r.StatusCode)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "config", "media.json")); !strings.Contains(string(b), "youtu.be/abc") {
		t.Fatal("media link not kept")
	}

	// The game closes: back to the save
	pid, _ := lnc.Running()
	killTree(t, pid)
	s = waitFor(t, e, "the save after the game", func(s engine.Snapshot) bool { return s.Live.State == "exited" })
	if s.Source != "save" {
		t.Fatalf("after exit: %+v", s.Live)
	}
	if _, it := find(t, s.Categories, "heart_pieces.001"); it.Done {
		t.Fatal("unsaved pickup still shown after the game closed")
	}
}
