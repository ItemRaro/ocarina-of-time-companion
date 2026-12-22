package engine

// Following the game it launched, through its memory (read-only).

import (
	"fmt"
	"log"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/config"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/live"
)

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
	pid := live.BiggestProcess(root)
	// /proc/<pid>/mem keeps the address space it was opened on: when the
	// process execs another program (an AppImage or script handing over to
	// the game), open it again.
	exe := live.ProcessExe(pid)
	if pid != e.memPID || exe != e.memExe {
		e.dropLive()
		m, err := live.Open(pid)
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
	r := live.ReadTables(e.mem, e.tables, e.ref)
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
		for _, h := range append(e.cfg.Get().Hints, live.DefaultHints...) {
			if t := live.Locate(e.mem, e.ref, h, 4<<20); t != nil {
				return e.found(t)
			}
		}
		e.sweep, e.sweepAt = live.SweepPlan(live.ReadableRegions(e.memPID, 4<<20)), 0
	}
	for budget := findBudgetPerT; budget > 0 && e.sweepAt < len(e.sweep); {
		w := e.sweep[e.sweepAt]
		e.sweepAt++
		if t := live.Locate(e.mem, e.ref, w.At, w.Half); t != nil {
			return e.found(t)
		}
		budget -= w.Half * 2
	}
	if e.sweepAt >= len(e.sweep) {
		e.sweep = nil // searched everything: wait for the next read
	}
	return false
}

func (e *Engine) found(t *live.Tables) bool {
	e.tables, e.sweep = t, nil
	hint := t.Records[0].Start
	if old := e.cfg.Get().Hints; len(old) == 0 || old[0] != hint {
		hints := []uint64{hint}
		for _, h := range old {
			if h != hint && len(hints) < 4 {
				hints = append(hints, h)
			}
		}
		e.cfg.Update(func(c *config.Config) { c.Hints = hints })
		if err := e.cfg.Save(); err != nil {
			log.Printf("saving the table address: %v", err)
		}
	}
	log.Printf("live: progress tables found at 0x%x", hint)
	return true
}
