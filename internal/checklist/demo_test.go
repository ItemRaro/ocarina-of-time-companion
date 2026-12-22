package checklist

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

// TestWriteDemoSave: with OOTC_DEMO_DIR set, writes a save with some of the
// rows done there (<dir>/slot_00/progress.sav), for screenshots by hand.
func TestWriteDemoSave(t *testing.T) {
	dir := os.Getenv("OOTC_DEMO_DIR")
	if dir == "" {
		t.Skip("set OOTC_DEMO_DIR")
	}
	cl, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := testutil.NewSave()
	s.Ints[gamedata.Murmur3("PlayerStatus.MaxLife")] = 36
	s.Strings[gamedata.StageKey] = "Kakariko_Village"
	r := rand.New(rand.NewSource(3))
	var set func(rule *gamedata.Rule)
	set = func(rule *gamedata.Rule) {
		switch {
		case rule == nil:
		case rule.B64 != "":
			s.SetB64(gamedata.ParseB64(rule.B64), true)
		case (rule.Name != "" || rule.Key != "") && rule.Eq == nil && rule.Gte == nil && rule.In == nil && rule.Index == nil:
			s.Bools[rule.Hash()] = true
		case len(rule.Any) > 0:
			set(&rule.Any[0])
		case len(rule.All) > 0:
			for i := range rule.All {
				set(&rule.All[i])
			}
		}
	}
	for _, c := range cl.Categories {
		for _, it := range c.Items {
			if e, ok := cl.Entries[it.ID]; ok && r.Intn(100) < 45 {
				set(e.Detect)
			}
		}
	}
	slot := filepath.Join(dir, "slot_00")
	testutil.Must(t, os.MkdirAll(slot, 0o755))
	if err := os.WriteFile(filepath.Join(slot, "progress.sav"), s.Encode(), 0o644); err != nil {
		t.Fatal(err)
	}
}
