package engine

// The recent-changes log: what the game just flipped, to find the flags of
// the rows still ticked by hand.

import (
	"fmt"
	"sort"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
)

func (e *Engine) recordChanges(before, after *gamedata.GameData, stage string) {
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
