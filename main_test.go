package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// The end-to-end test starts this test binary as a fake game: with
// OOTC_FAKE_GAME set, it keeps the live tables of the JSON state in that file
// in its memory (updating them in place when the file changes) until killed.
func TestMain(m *testing.M) {
	if path := os.Getenv("OOTC_FAKE_GAME"); path != "" {
		fakeGame(path)
		return
	}
	os.Exit(m.Run())
}

func fakeGame(path string) {
	var mem []byte
	var lastMod time.Time
	for {
		if st, err := os.Stat(path); err == nil && !st.ModTime().Equal(lastMod) {
			lastMod = st.ModTime()
			var s fakeSave
			if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &s) == nil {
				t, _ := s.Tables()
				if mem == nil {
					mem = make([]byte, 32<<20) // its own big block, like the game's heap
				}
				copy(mem[8<<20:], t)
			}
		}
		runtime.KeepAlive(mem)
		time.Sleep(50 * time.Millisecond)
	}
}

const (
	heartPiece = "Npc_Hylia_001_IsGetHeartPiece" // heart_pieces.001
	farore     = "IsGet.Item_FaroreWind"         // great_fairies.zoras_fountain_farores_wind
	skulltula  = uint64(0xBCE05898CE61F1C0)      // gold_skulltulas.001
	bean1      = uint32(0x5EEA40A6)              // magic_beans_planted.001
)

func TestMurmur3(t *testing.T) {
	if h := Murmur3("AttackByWeapon"); h != 0xB58C29C3 {
		t.Fatalf("murmur3 = 0x%X", h)
	}
}

func TestParseRoundTrip(t *testing.T) {
	s := newFakeSave()
	s.Bools[Murmur3(heartPiece)] = true
	s.Ints[Murmur3("PlayerStatus.MaxLife")] = 28
	s.Strings[stageKey] = "LostWood_Child"
	s.BoolArrs[0x40772671] = []bool{false, true, true}
	s.setB64(skulltula, true)
	g, err := ParseGameData(s.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if g.Entries[Murmur3(heartPiece)].Value != true || g.Entries[Murmur3("PlayerStatus.MaxLife")].Value != int64(28) {
		t.Fatal("inline values wrong")
	}
	if g.Entries[stageKey].Value != "LostWood_Child" {
		t.Fatalf("String64 = %v", g.Entries[stageKey].Value)
	}
	if arr := g.Entries[0x40772671].Value.([]Value); len(arr) != 3 || arr[1] != true || arr[0] != false {
		t.Fatalf("BoolArray = %v", arr)
	}
	if !g.Bool64[skulltula] || len(g.Bool64) != 1 {
		t.Fatal("64-bit keys wrong")
	}
	if _, err := ParseGameData([]byte("not a save at all, really not one")); err == nil {
		t.Fatal("garbage parsed")
	}
}

func rule(t *testing.T, js string) Rule {
	var r Rule
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRules(t *testing.T) {
	s := &fakeSave{Bools: map[uint32]bool{Murmur3("A"): true, Murmur3("B"): false}, Ints: map[uint32]int32{Murmur3("N"): 3, Murmur3("Z"): 0},
		Enums: map[uint32]uint32{Murmur3("E"): Murmur3("Complete")}, Strings: map[uint32]string{},
		BoolArrs: map[uint32][]bool{Murmur3("Arr"): {false, true}}}
	s.setB64(42, true)
	g, err := ParseGameData(s.Encode())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]State{
		`{"name":"A"}`: Yes, `{"name":"B"}`: No, `{"name":"Missing"}`: Unknown,
		`{"name":"N","gte":3}`: Yes, `{"name":"N","gte":4}`: No, `{"name":"N","lte":2}`: No,
		`{"name":"Z","eq":0}`: Yes, `{"name":"A","eq":true}`: Yes, `{"name":"A","eq":1}`: No, // JS ===
		`{"name":"E","eq":"Complete"}`: Yes, `{"name":"E","in":["Step","Complete"]}`: Yes,
		`{"name":"Arr","index":1}`: Yes, `{"name":"Arr","index":0}`: No, `{"name":"Arr","index":5}`: Unknown,
		`{"b64":"0x2A"}`: Yes, `{"b64":"0x2B"}`: No,
		`{"any":[{"name":"B"},{"name":"A"}]}`: Yes, `{"any":[{"name":"B"},{"name":"Missing"}]}`: Unknown,
		`{"all":[{"name":"A"},{"name":"B"}]}`: No, `{"all":[{"name":"A"},{"name":"Missing"}]}`: Unknown,
		`{"count":[{"name":"A"},{"name":"B"},{"name":"N"}],"gte":2}`: Yes,
		`{"count":[{"name":"A"},{"name":"B"}],"gte":2}`:              No,
		`{"sum":["N","A"],"gte":4}`:                                  Yes, `{"always":true}`: Yes,
		`{"key":"0x` + fmt.Sprintf("%08X", Murmur3("A")) + `"}`: Yes,
	}
	for js, want := range cases {
		if got := rule(t, js).Evaluate(g); got != want {
			t.Errorf("%s = %s, want %s", js, got, want)
		}
	}
}

func checkedSave() *fakeSave {
	s := newFakeSave()
	s.Bools[Murmur3(heartPiece)] = false
	s.Bools[Murmur3(farore)] = true
	s.Bools[bean1] = true
	s.Ints[Murmur3("PlayerStatus.MaxLife")] = 28
	s.Strings[stageKey] = "LostWood_Child"
	s.setB64(skulltula, true)
	return s
}

func find(t *testing.T, cats []CategoryView, id string) (CategoryView, ItemView) {
	t.Helper()
	for _, c := range cats {
		for _, it := range c.Items {
			if it.ID == id {
				return c, it
			}
		}
	}
	t.Fatalf("no row %s", id)
	return CategoryView{}, ItemView{}
}

func TestChecklist(t *testing.T) {
	cl, err := LoadChecklist()
	if err != nil {
		t.Fatal(err)
	}
	g, _ := ParseGameData(checkedSave().Encode())
	cats, sum := cl.Evaluate(g, map[string]bool{"grottos.kf_storms": true})
	if sum.Hearts != 7 {
		t.Errorf("hearts = %v", sum.Hearts)
	}
	if _, it := find(t, cats, "heart_pieces.001"); it.State != "no" || it.Done || it.Where == "" {
		t.Errorf("heart piece: %+v", it)
	}
	if c, it := find(t, cats, "gold_skulltulas.001"); !it.Done || c.Done != 1 || c.Total != 100 {
		t.Errorf("skulltula: %+v (%d/%d)", it, c.Done, c.Total)
	}
	if _, it := find(t, cats, "great_fairies.zoras_fountain_farores_wind"); !it.Done {
		t.Errorf("great fairy: %+v", it)
	}
	if c, it := find(t, cats, "magic_beans_planted.001"); !it.Done || c.Kind != "counter" {
		t.Errorf("bean spot: %+v", it)
	}
	if c, it := find(t, cats, "grottos.kf_storms"); it.State != "unmapped" || !it.Manual || !it.Done || c.Done != 1 {
		t.Errorf("grotto by hand: %+v", it)
	}
	if _, it := find(t, cats, "fairy_fountains.sfm"); it.Done {
		t.Errorf("fairy fountain: %+v", it)
	}
	// Without a save: nothing done, nothing claimed
	cats, _ = cl.Evaluate(nil, nil)
	if _, it := find(t, cats, "gold_skulltulas.001"); it.Done || it.State != "unknown" {
		t.Errorf("no save: %+v", it)
	}
}

const testBase = 0x1010_0000_0000

func TestLocateAndReadLive(t *testing.T) {
	s := checkedSave()
	ref, _ := ParseGameData(s.Encode())
	tables, boolAt := s.Tables()
	mem := &fakeMem{base: testBase, buf: tables}
	lt := Locate(mem, ref, testBase+uint64(boolAt), 4<<20)
	if lt == nil {
		t.Fatal("tables not found")
	}
	if lt.Records[0].Start != testBase+uint64(boolAt) || len(lt.Records) != 4 || lt.B64Count != len(s.AllB64) {
		t.Fatalf("found %+v", lt)
	}
	r := ReadLive(mem, lt, ref)
	if r == nil || !r.Matches || r.Stage != "LostWood_Child" {
		t.Fatalf("live read: %+v", r)
	}
	// Picked up in game, not saved yet
	s.Bools[Murmur3(heartPiece)] = true
	s.setB64(0x1234, true)
	tables, _ = s.Tables()
	copy(mem.buf, tables)
	r2 := ReadLive(mem, lt, ref)
	if r2.Data.Entries[Murmur3(heartPiece)].Value != true || !r2.Data.Bool64[0x1234] || r2.Fingerprint == r.Fingerprint {
		t.Fatal("live change not seen")
	}
	// Another file loaded: most of what the save has set is gone
	other := checkedSave()
	for h := range other.Bools {
		other.Bools[h] = false
	}
	other.B64 = nil
	tables, _ = other.Tables()
	copy(mem.buf, tables)
	if r3 := ReadLive(mem, lt, ref); r3 == nil || r3.Matches {
		t.Fatal("another file counted as this playthrough")
	}
	// Tables gone (freed): ReadLive says so
	copy(mem.buf, make([]byte, len(mem.buf)))
	if ReadLive(mem, lt, ref) != nil {
		t.Fatal("read from freed tables")
	}
}

func TestSweepFindsTablesAnywhere(t *testing.T) {
	s := checkedSave()
	ref, _ := ParseGameData(s.Encode())
	tables, _ := s.Tables()
	block := make([]byte, 300<<20)
	copy(block[211<<20:], tables)
	base := uint64(0x7f00_0000_0000)
	mem := &fakeMem{base: base, buf: block}
	for _, h := range defaultHints {
		if Locate(mem, ref, h, 4<<20) != nil {
			t.Fatal("found at a hint that isn't there")
		}
	}
	var lt *LiveTables
	for _, w := range sweepPlan([]region{{base, base + uint64(len(block))}, {0x1000, 0x2000}}) {
		if lt = Locate(mem, ref, w.at, w.half); lt != nil {
			break
		}
	}
	if lt == nil {
		t.Fatal("sweep missed the tables")
	}
}

func TestProcMemReadsOnlyWhatItMayRead(t *testing.T) {
	m, err := openProcMem(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	buf := []byte("progress tables live here")
	got := m.Read(uint64(uintptr(unsafe.Pointer(&buf[0]))), len(buf))
	if string(got) != string(buf) {
		t.Fatalf("read %q", got)
	}
	if m.Read(8, 16) != nil {
		t.Fatal("an unmapped address read as data")
	}
	if len(readableRegions(os.Getpid(), 1)) == 0 {
		t.Fatal("no regions in /proc/self/maps")
	}
}

func TestResolveGame(t *testing.T) {
	dir := t.TempDir()
	if _, err := ResolveGame(dir); err == nil {
		t.Fatal("empty folder resolved")
	}
	os.WriteFile(filepath.Join(dir, "hookshot_log.txt"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "Hookshot-v3.0.2-x86_64.AppImage"), nil, 0o755)
	os.WriteFile(filepath.Join(dir, "hookshot"), nil, 0o755)
	if p, err := ResolveGame(dir); err != nil || filepath.Base(p) != "hookshot" {
		t.Fatalf("resolved %q, %v", p, err)
	}
	os.WriteFile(filepath.Join(dir, "notexec"), nil, 0o644)
	if _, err := ResolveGame(filepath.Join(dir, "notexec")); err == nil {
		t.Fatal("a non-executable file resolved")
	}
}

// waitFor: the engine's next snapshot that passes ok.
func waitFor(t *testing.T, e *Engine, what string, ok func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.Now().Add(180 * time.Second) // -race makes the sweep ~10x slower
	var s Snapshot
	for time.Now().Before(deadline) {
		e.tick(false)
		s = Snapshot{}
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
	os.Rename(path+".tmp", path)
}

// The whole thing: the companion starts the "game" (this test binary as a fake
// game) and follows it live through /proc/<pid>/mem under Yama ptrace_scope 1,
// then falls back to the save when it closes. Also the HTTP API and SSE.
func TestEndToEnd(t *testing.T) {
	root := t.TempDir()
	save := checkedSave()
	slot := filepath.Join(root, "save", "0123456789abcdef", "slot_00")
	os.MkdirAll(slot, 0o755)
	os.WriteFile(filepath.Join(slot, "progress.sav"), save.Encode(), 0o644)
	stateFile := filepath.Join(root, "live.json")
	writeJSON(t, stateFile, save)
	gameDir := filepath.Join(root, "game")
	os.MkdirAll(gameDir, 0o755)
	self, _ := os.Executable()
	script := fmt.Sprintf("#!/bin/sh\nexport OOTC_FAKE_GAME=%q\nexec %q -test.run=^$\n", stateFile, self)
	os.WriteFile(filepath.Join(gameDir, "hookshot"), []byte(script), 0o755)

	cfg := LoadConfig(filepath.Join(root, "config", "config.json"))
	cfg.Update(func(c *Config) { c.GamePath = gameDir; c.SaveDir = filepath.Dir(slot) })
	cl, err := LoadChecklist()
	if err != nil {
		t.Fatal(err)
	}
	manual := OpenManual(filepath.Join(root, "config", "manual.json"))
	launcher := &Launcher{logPath: filepath.Join(root, "game.log")}
	e := NewEngine(cfg, cl, manual, launcher)

	s := waitFor(t, e, "the save", func(s Snapshot) bool { return s.Source == "save" })
	if s.Live.State != "off" || s.Slot != "slot_00" || s.Stage != "LostWood_Child" {
		t.Fatalf("before the game: %+v", s.Live)
	}

	srv := httptest.NewServer((&Server{engine: e, cfg: cfg, launcher: launcher, manual: manual}).Handler())
	defer srv.Close()
	if r, err := http.Post(srv.URL+"/api/launch", "application/json", nil); err != nil || r.StatusCode != 204 {
		t.Fatalf("launch: %v %v", r, err)
	}
	defer func() {
		if pid, _ := launcher.Running(); pid != 0 {
			for _, p := range descendants(pid) {
				if proc, err := os.FindProcess(p); err == nil {
					proc.Kill()
				}
			}
		}
	}()
	s = waitFor(t, e, "live", func(s Snapshot) bool { return s.Live.State == "live" })
	if s.Source != "live" {
		t.Fatalf("live source: %+v", s)
	}
	if _, it := find(t, s.Categories, "heart_pieces.001"); it.Done {
		t.Fatal("heart piece done before it was picked up")
	}

	// Picked up in the game; the save doesn't know yet
	save.Bools[Murmur3(heartPiece)] = true
	writeJSON(t, stateFile, save)
	s = waitFor(t, e, "the live pickup", func(s Snapshot) bool {
		_, it := find(t, s.Categories, "heart_pieces.001")
		return it.Done
	})
	if s.Source != "live" || len(s.Changes) == 0 || !strings.Contains(s.Changes[0].Label, "Heart Pieces") {
		t.Fatalf("changes: %+v", s.Changes)
	}

	// The page: state, SSE, hand ticks
	r, _ := http.Get(srv.URL + "/api/state")
	var got Snapshot
	json.NewDecoder(r.Body).Decode(&got)
	r.Body.Close()
	if got.Source != "live" {
		t.Fatalf("api/state: %+v", got.Live)
	}
	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(resp.Body).ReadString('\n')
	resp.Body.Close()
	if !strings.HasPrefix(line, "data: {") {
		t.Fatalf("SSE: %q", line)
	}
	if r, _ := http.Post(srv.URL+"/api/manual", "application/json", strings.NewReader(`{"id":"grottos.zr_open","done":true}`)); r.StatusCode != 204 {
		t.Fatalf("manual: %d", r.StatusCode)
	}
	s = waitFor(t, e, "the hand tick", func(s Snapshot) bool { _, it := find(t, s.Categories, "grottos.zr_open"); return it.Done })
	if b, _ := os.ReadFile(filepath.Join(root, "config", "manual.json")); !strings.Contains(string(b), "grottos.zr_open") {
		t.Fatal("hand tick not kept")
	}
	page, _ := http.Get(srv.URL + "/")
	if page.StatusCode != 200 {
		t.Fatal("no page")
	}

	// The game closes: back to the save
	pid, _ := launcher.Running()
	for _, p := range descendants(pid) {
		if proc, err := os.FindProcess(p); err == nil {
			proc.Kill()
		}
	}
	s = waitFor(t, e, "the save after the game", func(s Snapshot) bool { return s.Live.State == "exited" })
	if s.Source != "save" {
		t.Fatalf("after exit: %+v", s.Live)
	}
	if _, it := find(t, s.Categories, "heart_pieces.001"); it.Done {
		t.Fatal("unsaved pickup still shown after the game closed")
	}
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
