package main

// The engine: follows the newest save, the game it launched (live memory),
// and pushes the checklist to every open page whenever something changes.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	tickEvery      = 500 * time.Millisecond // saves and the game's process; memory only when due
	retryEvery     = 30 * time.Second       // tables not found / other file: look again this soon at most
	maxChanges     = 60
	findBudgetPerT = 2 * sweepHalf * 2 // bytes of memory a tick may scan while searching
)

type Change struct {
	At    string `json:"at"`
	Stage string `json:"stage,omitempty"`
	Key   string `json:"key"`
	What  string `json:"what"`            // "on" / "off" / "a -> b"
	Label string `json:"label,omitempty"` // checklist rows this key belongs to
}

type LiveStatus struct {
	State  string `json:"state"`          // off, searching, waiting, live, no-access, exited
	Code   string `json:"code,omitempty"` // which message (the page translates it)
	Detail string `json:"detail,omitempty"`
	PID    int    `json:"pid,omitempty"`
	Every  int    `json:"every,omitempty"`    // seconds between memory reads
	Last   int64  `json:"lastRead,omitempty"` // unix ms of the last memory read
	Next   int64  `json:"nextRead,omitempty"` // unix ms of the next one
}

type Snapshot struct {
	Source     string         `json:"source"` // live, save, none
	Slot       string         `json:"slot,omitempty"`
	SaveDir    string         `json:"saveDir,omitempty"`
	SavedAt    string         `json:"savedAt,omitempty"`
	Stage      string         `json:"stage,omitempty"`
	Live       LiveStatus     `json:"live"`
	Game       string         `json:"game,omitempty"`
	CanLaunch  bool           `json:"canLaunch"`
	Summary    Summary        `json:"summary"`
	Categories []CategoryView `json:"categories"`
	Changes    []Change       `json:"changes"`
	Version    string         `json:"version"`
	Now        int64          `json:"now"` // unix ms, so pages on other machines can count down
}

type Engine struct {
	cfg       *ConfigStore
	checklist *Checklist
	manual    *ManualStore
	launcher  *Launcher

	mu       sync.Mutex
	subs     map[chan []byte]bool
	last     []byte
	snapshot Snapshot

	// followed on the engine goroutine only
	slot      string
	saveMtime time.Time
	ref       *GameData
	current   *GameData
	memPID    int
	memExe    string // the program the pid ran when its memory was opened
	mem       *procMem
	tables    *LiveTables
	sweep     []sweepWindow
	sweepAt   int
	nextRead  time.Time
	lastRead  time.Time
	lastLive  LiveStatus
	readNow   chan struct{}
	lastPrint string
	stage     string
	// liveChanged: what the page shows moved since the last publish
	liveChanged bool
	changes     []Change
	keyLabels   map[string]string
	dirty       chan struct{}
}

func NewEngine(cfg *ConfigStore, cl *Checklist, manual *ManualStore, l *Launcher) *Engine {
	e := &Engine{cfg: cfg, checklist: cl, manual: manual, launcher: l, subs: map[chan []byte]bool{}, dirty: make(chan struct{}, 1),
		readNow: make(chan struct{}, 1)}
	e.keyLabels = cl.keyLabels()
	return e
}

// Poke: recompute now (a hand tick, a new setting).
func (e *Engine) Poke() {
	select {
	case e.dirty <- struct{}{}:
	default:
	}
}

// ReadNow: read the game's memory on the next tick instead of waiting.
func (e *Engine) ReadNow() {
	select {
	case e.readNow <- struct{}{}:
	default:
	}
	e.Poke()
}

func (e *Engine) Run() {
	t := time.NewTicker(tickEvery)
	defer t.Stop()
	e.tick(true)
	for {
		select {
		case <-t.C:
			e.tick(false)
		case <-e.dirty:
			e.tick(true)
		}
	}
}

func (e *Engine) tick(force bool) {
	select {
	case <-e.readNow:
		e.nextRead = time.Time{}
	default:
	}
	select {
	case <-e.dirty: // a hand tick or new setting arrived between ticks
		force = true
	default:
	}
	changed := e.followSave()
	status := e.followLive()
	if e.liveChanged {
		changed = true
		e.liveChanged = false
	}
	e.mu.Lock()
	prevStatus := e.snapshot.Live
	e.mu.Unlock()
	if changed || force || status != prevStatus {
		e.publish(status)
	}
}

// ---------- saves ----------

func (e *Engine) saveDir() string {
	c := e.cfg.Get()
	if c.SaveDir != "" {
		return c.SaveDir
	}
	return autoSaveDir(c.GamePath)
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

func readSaveStable(path string) (*GameData, error) {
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
			return ParseGameData(b)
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

// autoSaveDir: Hookshot's user folder holding slot_* folders, newest first:
// ~/.local/share/hookshot/save/<id> on Linux, <game>/user/save/<id> next to
// the game, and Longshot's folders the same way.
func autoSaveDir(gamePath string) string {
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
	}
	return best
}

// ---------- live memory ----------

func (e *Engine) closeMem() {
	if e.mem != nil {
		e.mem.Close()
	}
	e.mem, e.memPID, e.memExe, e.tables, e.sweep = nil, 0, "", nil, nil
	e.lastPrint, e.lastLive, e.lastRead = "", LiveStatus{}, time.Time{}
}

func (e *Engine) followLive() LiveStatus {
	root, exited := e.launcher.Running()
	if root == 0 {
		e.dropLive()
		if exited != "" {
			return LiveStatus{State: "exited", Code: "exited", Detail: exited}
		}
		return LiveStatus{State: "off", Code: "off", Detail: "Start the game from here to follow it live; until then the page follows your saves."}
	}
	pid := biggestProcess(root)
	// /proc/<pid>/mem keeps the address space it was opened on: when the
	// process execs another program (an AppImage or script handing over to
	// the game), open it again.
	exe := processExe(pid)
	if pid != e.memPID || exe != e.memExe {
		e.dropLive()
		m, err := openProcMem(pid)
		if err != nil {
			return LiveStatus{State: "no-access", Code: "no-access", PID: pid, Detail: err.Error()}
		}
		e.mem, e.memPID, e.memExe = m, pid, exe
		e.nextRead = time.Time{} // a new game: read right away
	}
	if e.ref == nil {
		return LiveStatus{State: "waiting", Code: "no-save", PID: pid, Detail: "No save yet: save once in the game (the save tells the companion where to look)."}
	}
	every := e.cfg.Get().Every()
	now := time.Now()
	if e.sweep == nil && now.Before(e.nextRead) {
		return e.timed(e.lastLive, every) // not due: what the last read said
	}
	st := e.readLive(pid)
	if st.State == "searching" {
		e.nextRead = time.Time{} // keep looking on the next ticks
	} else {
		e.lastRead = now
		wait := every
		if st.State != "live" {
			wait = min(every, retryEvery)
		}
		e.nextRead = now.Add(wait)
	}
	e.lastLive = st
	return e.timed(st, every)
}

func (e *Engine) timed(st LiveStatus, every time.Duration) LiveStatus {
	st.Every = int(every / time.Second)
	if !e.lastRead.IsZero() {
		st.Last = e.lastRead.UnixMilli()
	}
	if !e.nextRead.IsZero() && st.State != "searching" {
		st.Next = e.nextRead.UnixMilli()
	}
	return st
}

// readLive: one read of the game's memory (or one slice of the search for it).
func (e *Engine) readLive(pid int) LiveStatus {
	if e.tables == nil {
		if !e.find() {
			if e.sweep == nil {
				return LiveStatus{State: "waiting", Code: "no-tables", PID: pid, Detail: "Progress tables not found yet. Load your file in the game."}
			}
			return LiveStatus{State: "searching", Code: "searching", PID: pid, Detail: fmt.Sprintf("%d/%d", e.sweepAt, len(e.sweep))}
		}
	}
	r := ReadLive(e.mem, e.tables, e.ref)
	if r == nil {
		e.tables = nil // moved (new file loaded, area reload): look again
		return LiveStatus{State: "searching", Code: "moved", PID: pid, Detail: "The tables moved; looking again"}
	}
	if !r.Matches {
		if e.current != e.ref {
			e.current = e.ref
			e.liveChanged = true
		}
		return LiveStatus{State: "waiting", Code: "other-file", PID: pid, Detail: "The game isn't in the file of the newest save (title screen or another file): showing the save."}
	}
	if r.Fingerprint != e.lastPrint {
		prev := e.current
		e.lastPrint = r.Fingerprint
		e.current = r.Data
		e.stage = r.Stage
		if prev != nil {
			e.recordChanges(prev, r.Data, r.Stage)
		}
		e.liveChanged = true
	}
	return LiveStatus{State: "live", Code: "live", PID: pid}
}

func (e *Engine) dropLive() {
	if e.mem != nil {
		e.closeMem()
		if e.ref != nil {
			e.current = e.ref
		}
		e.liveChanged = true
	}
	e.stage = ""
}

// find: the remembered spots first (cheap), then one slice of the sweep per tick.
func (e *Engine) find() bool {
	if e.sweep == nil {
		for _, h := range append(e.cfg.Get().Hints, defaultHints...) {
			if t := Locate(e.mem, e.ref, h, 4<<20); t != nil {
				return e.found(t)
			}
		}
		e.sweep, e.sweepAt = sweepPlan(readableRegions(e.memPID, 4<<20)), 0
	}
	for budget := findBudgetPerT; budget > 0 && e.sweepAt < len(e.sweep); {
		w := e.sweep[e.sweepAt]
		e.sweepAt++
		if t := Locate(e.mem, e.ref, w.at, w.half); t != nil {
			return e.found(t)
		}
		budget -= w.half * 2
	}
	if e.sweepAt >= len(e.sweep) {
		e.sweep = nil // searched everything: wait for the next read
	}
	return false
}

func (e *Engine) found(t *LiveTables) bool {
	e.tables, e.sweep = t, nil
	hint := t.Records[0].Start
	if old := e.cfg.Get().Hints; len(old) == 0 || old[0] != hint {
		hints := []uint64{hint}
		for _, h := range old {
			if h != hint && len(hints) < 4 {
				hints = append(hints, h)
			}
		}
		e.cfg.Update(func(c *Config) { c.Hints = hints })
		if err := e.cfg.Save(); err != nil {
			log.Printf("saving the table address: %v", err)
		}
	}
	log.Printf("live: progress tables found at 0x%x", hint)
	return true
}

// ---------- recent changes (to find flags for the rows read by hand) ----------

func (e *Engine) recordChanges(before, after *GameData, stage string) {
	now := time.Now().Format("15:04:05")
	var out []Change
	for h, a := range after.Entries {
		if a.Type != "Bool" && a.Type != "Int" && a.Type != "Enum" {
			continue
		}
		b, ok := before.Entries[h]
		if !ok || b.Value == a.Value {
			continue
		}
		key := fmt.Sprintf("0x%08X", h)
		what := fmt.Sprint(b.Value, " -> ", a.Value)
		if a.Type == "Bool" {
			what = map[bool]string{true: "on", false: "off"}[a.Value == true]
		} else if a.Type == "Int" && e.keyLabels[key] == "" {
			continue // timers and counters change all the time
		}
		out = append(out, Change{now, stage, key, a.Type + " " + what, e.keyLabels[key]})
	}
	for k := range after.Bool64 {
		if !before.Bool64[k] {
			key := fmt.Sprintf("0x%016X", k)
			out = append(out, Change{now, stage, key, "placed object taken", e.keyLabels[key]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	if len(out) > 20 {
		out = append(out[:20], Change{now, stage, "", fmt.Sprintf("… and %d more", len(out)-20), ""})
	}
	e.changes = append(out, e.changes...)
	if len(e.changes) > maxChanges {
		e.changes = e.changes[:maxChanges]
	}
}

// keyLabels: key -> the checklist rows whose rule reads it.
func (c *Checklist) keyLabels() map[string]string {
	out := map[string]string{}
	add := func(key, label string) {
		if out[key] == "" {
			out[key] = label
		} else if !strings.Contains(out[key], label) {
			out[key] += "; " + label
		}
	}
	var walk func(r *Rule, label string)
	walk = func(r *Rule, label string) {
		if r == nil {
			return
		}
		switch {
		case r.B64 != "":
			add(fmt.Sprintf("0x%016X", parseB64(r.B64)), label)
		case r.Name != "" || r.Key != "":
			add(fmt.Sprintf("0x%08X", r.hash()), label)
		}
		for _, s := range [][]Rule{r.Any, r.All, r.Count} {
			for i := range s {
				walk(&s[i], label)
			}
		}
	}
	for _, cat := range c.Categories {
		for _, it := range cat.Items {
			if m, ok := c.Entries[it.ID]; ok {
				walk(m.Detect, cat.Label+": "+it.Name)
			}
		}
	}
	return out
}

// ---------- publishing ----------

func (e *Engine) publish(status LiveStatus) {
	cats, sum := e.checklist.Evaluate(e.current, e.manual.Snapshot())
	s := Snapshot{Source: "none", Live: status, Summary: sum, Categories: cats, Changes: e.changes,
		Game: e.cfg.Get().GamePath, CanLaunch: e.cfg.Get().GamePath != "", Version: version, SaveDir: e.saveDir(),
		Now: time.Now().UnixMilli()}
	if s.Changes == nil {
		s.Changes = []Change{}
	}
	if e.slot != "" {
		s.Slot = filepath.Base(e.slot)
		s.SavedAt = e.saveMtime.Format("2006-01-02 15:04:05")
	}
	switch {
	case status.State == "live":
		s.Source, s.Stage = "live", e.stage
	case e.current != nil:
		s.Source = "save"
		if v, ok := e.current.Entries[stageKey]; ok {
			s.Stage, _ = v.Value.(string)
		}
	}
	b, err := json.Marshal(s)
	if err != nil {
		log.Printf("state: %v", err)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.snapshot, e.last = s, b
	for ch := range e.subs {
		select {
		case ch <- b:
		default: // a slow page skips this one; it gets the next
		}
	}
}

func (e *Engine) Subscribe() (chan []byte, []byte) {
	ch := make(chan []byte, 4)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.subs[ch] = true
	return ch, e.last
}

func (e *Engine) Unsubscribe(ch chan []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.subs, ch)
}

// Snapshot: the last published state.
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshot
}

func (e *Engine) Current() []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.last
}
