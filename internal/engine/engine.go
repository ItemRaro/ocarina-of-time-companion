// Package engine follows the newest save and the launched game and pushes
// the checklist to every open page when something changes.
package engine

// The engine: follows the newest save, the game it launched (live memory),
// and pushes the checklist to every open page whenever something changes.

import (
	"encoding/json"
	"log"
	"path/filepath"
	"sync"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/checklist"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/config"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/launcher"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/live"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/store"
)

const (
	tickEvery      = 500 * time.Millisecond // saves and the game's process; memory only when due
	retryEvery     = 30 * time.Second       // tables not found / other file: look again this soon at most
	maxChanges     = 60
	findBudgetPerT = 2 * live.SweepHalf * 2 // bytes of memory a tick may scan while searching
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
	Source     string                   `json:"source"` // live, save, none
	Slot       string                   `json:"slot,omitempty"`
	SaveDir    string                   `json:"saveDir,omitempty"`
	SavedAt    string                   `json:"savedAt,omitempty"`
	Stage      string                   `json:"stage,omitempty"`
	Live       LiveStatus               `json:"live"`
	Game       string                   `json:"game,omitempty"`
	CanLaunch  bool                     `json:"canLaunch"`
	Summary    checklist.Summary        `json:"summary"`
	Categories []checklist.CategoryView `json:"categories"`
	Changes    []Change                 `json:"changes"`
	Version    string                   `json:"version"`
	Now        int64                    `json:"now"` // unix ms, so pages on other machines can count down
}

type Engine struct {
	cfg       *config.Store
	checklist *checklist.Checklist
	manual    *store.ManualStore
	launcher  *launcher.Launcher

	mu       sync.Mutex
	subs     map[chan []byte]bool
	last     []byte
	snapshot Snapshot

	// followed on the engine goroutine only
	slot      string
	saveMtime time.Time
	ref       *gamedata.GameData
	current   *gamedata.GameData
	memPID    int
	memExe    string // the program the pid ran when its memory was opened
	mem       *live.ProcMem
	tables    *live.Tables
	sweep     []live.SweepWindow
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

// Version goes out with every state (the page shows it).
var Version = "dev"

func New(cfg *config.Store, cl *checklist.Checklist, manual *store.ManualStore, l *launcher.Launcher) *Engine {
	e := &Engine{cfg: cfg, checklist: cl, manual: manual, launcher: l, subs: map[chan []byte]bool{}, dirty: make(chan struct{}, 1),
		readNow: make(chan struct{}, 1)}
	e.keyLabels = cl.KeyLabels()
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
	e.Tick(true)
	for {
		select {
		case <-t.C:
			e.Tick(false)
		case <-e.dirty:
			e.Tick(true)
		}
	}
}

// Tick: one step (Run calls it; tests drive it by hand).
func (e *Engine) Tick(force bool) {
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

func (e *Engine) publish(status LiveStatus) {
	cats, sum := e.checklist.Evaluate(e.current, e.manual.Snapshot())
	s := Snapshot{Source: "none", Live: status, Summary: sum, Categories: cats, Changes: e.changes,
		Game: e.cfg.Get().GamePath, CanLaunch: e.cfg.Get().GamePath != "", Version: Version, SaveDir: e.saveDir(),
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
		if v, ok := e.current.Entries[gamedata.StageKey]; ok {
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
