package server

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/checklist"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/config"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/engine"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/launcher"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/store"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.Must(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	testutil.Must(t, ln.Close())
	return port
}

func get(t *testing.T, url string) (int, error) {
	t.Helper()
	// a new connection each time, like a browser after the page moved
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	r, err := c.Get(url)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, r.Body)
	closeBody(t, r)
	return r.StatusCode, nil
}

func TestCheckListen(t *testing.T) {
	for _, ok := range [][2]string{{"127.0.0.1", "8787"}, {"0.0.0.0", "80"}, {"localhost", "65535"}, {"::1", "8080"}, {"", "8787"}} {
		if _, err := checkListen(ok[0], ok[1]); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][2]string{{"my pc", "8787"}, {"127.0.0.1", "0"}, {"127.0.0.1", "70000"}, {"127.0.0.1", "abc"}} {
		if _, err := checkListen(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// The settings move the page to another port, and to another IP on the
// same port (which has to free the port first), while the companion runs.
func TestFrontMove(t *testing.T) {
	f := &Front{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })}
	p1, p2 := freePort(t), freePort(t)
	testutil.Must(t, f.Start("127.0.0.1:"+strconv.Itoa(p1)))
	defer f.Stop()
	if code, err := get(t, "http://127.0.0.1:"+strconv.Itoa(p1)); err != nil || code != 200 {
		t.Fatalf("first address: %d %v", code, err)
	}
	testutil.Must(t, f.Move("127.0.0.1:"+strconv.Itoa(p2)))
	if code, err := get(t, "http://127.0.0.1:"+strconv.Itoa(p2)); err != nil || code != 200 {
		t.Fatalf("after the move: %d %v", code, err)
	}
	if _, err := get(t, "http://127.0.0.1:"+strconv.Itoa(p1)); err == nil {
		t.Fatal("the old port still answers")
	}
	testutil.Must(t, f.Move("0.0.0.0:"+strconv.Itoa(p2))) // same port, all interfaces
	if f.Addr() != "0.0.0.0:"+strconv.Itoa(p2) && f.Addr() != "[::]:"+strconv.Itoa(p2) {
		t.Fatalf("addr %s", f.Addr())
	}
	if code, err := get(t, "http://127.0.0.1:"+strconv.Itoa(p2)); err != nil || code != 200 {
		t.Fatalf("on 0.0.0.0: %d %v", code, err)
	}
	// a port someone else holds: the page stays where it was
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.Must(t, err)
	defer func() { _ = busy.Close() }()
	if err := f.Move(busy.Addr().String()); err == nil {
		t.Fatal("moved onto a busy port")
	}
	if code, err := get(t, "http://127.0.0.1:"+strconv.Itoa(p2)); err != nil || code != 200 {
		t.Fatalf("after a failed move: %d %v", code, err)
	}
}

// First run: /api/config says so until the settings are saved once; saving
// a new port moves the page there and keeps it in config.json.
func TestSettingsFirstRunAndPort(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Load(filepath.Join(dir, "config.json"))
	if cfg.Existed() {
		t.Fatal("a missing config file existed")
	}
	cl, err := checklist.Load()
	testutil.Must(t, err)
	manual := store.OpenManual(filepath.Join(dir, "manual.json"))
	lnc := launcher.New("")
	srv := &Server{Config: cfg, StateDir: dir, Checklist: cl, Manual: manual, Launcher: lnc,
		Engine: engine.New(cfg, cl, manual, lnc)}
	f := &Front{Handler: srv.Handler()}
	srv.Front = f
	srv.SetFirstRun(true)
	p1, p2 := freePort(t), freePort(t)
	testutil.Must(t, f.Start("127.0.0.1:"+strconv.Itoa(p1)))
	defer f.Stop()
	base := "http://127.0.0.1:" + strconv.Itoa(p1)

	var c configView
	r, err := http.Get(base + "/api/config")
	testutil.Must(t, err)
	testutil.Must(t, json.NewDecoder(r.Body).Decode(&c))
	closeBody(t, r)
	if !c.FirstRun || c.ListenHost != "127.0.0.1" || c.ListenPort != p1 || !c.CanControl {
		t.Fatalf("first config: %+v", c)
	}
	r, err = http.Post(base+"/api/config", "application/json",
		strings.NewReader(`{"listenHost":"127.0.0.1","listenPort":`+strconv.Itoa(p2)+`}`))
	testutil.Must(t, err)
	testutil.Must(t, json.NewDecoder(r.Body).Decode(&c))
	closeBody(t, r)
	if r.StatusCode != 200 || c.FirstRun || c.ListenPort != p2 {
		t.Fatalf("after saving: %d %+v", r.StatusCode, c)
	}
	if code, err := get(t, "http://127.0.0.1:"+strconv.Itoa(p2)+"/api/config"); err != nil || code != 200 {
		t.Fatalf("new port: %d %v", code, err)
	}
	if got := config.Load(filepath.Join(dir, "config.json")); !got.Existed() || got.Get().Listen != "127.0.0.1:"+strconv.Itoa(p2) {
		t.Fatalf("config.json: %+v", got.Get())
	}
	r, err = http.Post("http://127.0.0.1:"+strconv.Itoa(p2)+"/api/config", "application/json", strings.NewReader(`{"listenHost":"not an ip"}`))
	testutil.Must(t, err)
	closeBody(t, r)
	if r.StatusCode != 400 {
		t.Fatalf("bad IP: %d", r.StatusCode)
	}
}
