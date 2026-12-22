package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

func closeBody(t *testing.T, r *http.Response) {
	t.Helper()
	testutil.Must(t, r.Body.Close())
}

func TestControlOnlyFromThisMachine(t *testing.T) {
	s := &Server{}
	called := false
	h := s.local(func(http.ResponseWriter, *http.Request) { called = true })
	req := httptest.NewRequest("POST", "/api/launch", nil)
	req.RemoteAddr = "192.168.0.20:5000"
	w := httptest.NewRecorder()
	h(w, req)
	if called || w.Code != http.StatusForbidden {
		t.Fatal("a LAN machine could start the game")
	}
	req.RemoteAddr = "127.0.0.1:5000"
	h(httptest.NewRecorder(), req)
	if !called {
		t.Fatal("this machine couldn't")
	}
}

func TestTranslationOverride(t *testing.T) {
	dir := t.TempDir()
	testutil.Must(t, os.WriteFile(filepath.Join(dir, "pt-BR.json"), []byte(`{"areas":{"Kokiri Forest":"Floresta dos Kokiri"}}`), 0o644))
	srv := httptest.NewServer((&Server{StateDir: dir}).Handler())
	defer srv.Close()
	r, err := http.Get(srv.URL + "/i18n/pt-BR.json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Areas map[string]string `json:"areas"`
		UI    map[string]any    `json:"ui"`
	}
	testutil.Must(t, json.NewDecoder(r.Body).Decode(&got))
	closeBody(t, r)
	if got.Areas["Kokiri Forest"] != "Floresta dos Kokiri" || got.Areas["Lost Woods"] == "" || len(got.UI) == 0 {
		t.Fatalf("merged: %v", got.Areas["Kokiri Forest"])
	}
	if r, _ := http.Get(srv.URL + "/i18n/..%2fconfig.json"); r.StatusCode != 404 {
		t.Fatal("path escape")
	}
}
