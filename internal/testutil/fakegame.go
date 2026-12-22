package testutil

import (
	"encoding/json"
	"os"
	"runtime"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
)

// Keys of rows the tests check.
const (
	HeartPiece = "Npc_Hylia_001_IsGetHeartPiece" // heart_pieces.001
	Farore     = "IsGet.Item_FaroreWind"         // great_fairies.zoras_fountain_farores_wind
	Skulltula  = uint64(0xBCE05898CE61F1C0)      // gold_skulltulas.001
	Bean1      = uint32(0x5EEA40A6)              // magic_beans_planted.001
)

// CheckedSave: a save with a few rows set (heart piece 1 not yet).
func CheckedSave() *Save {
	s := NewSave()
	s.Bools[gamedata.Murmur3(HeartPiece)] = false
	s.Bools[gamedata.Murmur3(Farore)] = true
	s.Bools[Bean1] = true
	s.Ints[gamedata.Murmur3("PlayerStatus.MaxLife")] = 28
	s.Strings[gamedata.StageKey] = "LostWood_Child"
	s.SetB64(Skulltula, true)
	return s
}

// RunFakeGame: be the game. Keeps the live tables of the JSON state in path
// in this process's memory, updating them in place when the file changes,
// until killed (tests re-execute their binary with OOTC_FAKE_GAME set).
func RunFakeGame(path string) {
	var mem []byte
	var lastMod time.Time
	for {
		if st, err := os.Stat(path); err == nil && !st.ModTime().Equal(lastMod) {
			lastMod = st.ModTime()
			var s Save
			if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &s) == nil {
				t, _ := s.Tables()
				if mem == nil {
					mem = make([]byte, 32<<20) // its own big block, like the game's heap
				}
				copy(mem[8<<20:], t)
				clear(t) // one copy of the tables, like the game: no stale twin in the heap
			}
		}
		runtime.KeepAlive(mem)
		time.Sleep(50 * time.Millisecond)
	}
}

// Must: test setup that has to work.
func Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
