package gamedata_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

func TestMurmur3(t *testing.T) {
	if h := gamedata.Murmur3("AttackByWeapon"); h != 0xB58C29C3 {
		t.Fatalf("murmur3 = 0x%X", h)
	}
}

func TestParseRoundTrip(t *testing.T) {
	s := testutil.NewSave()
	s.Bools[gamedata.Murmur3(testutil.HeartPiece)] = true
	s.Ints[gamedata.Murmur3("PlayerStatus.MaxLife")] = 28
	s.Strings[gamedata.StageKey] = "LostWood_Child"
	s.BoolArrs[0x40772671] = []bool{false, true, true}
	s.SetB64(testutil.Skulltula, true)
	g, err := gamedata.ParseGameData(s.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if g.Entries[gamedata.Murmur3(testutil.HeartPiece)].Value != true || g.Entries[gamedata.Murmur3("PlayerStatus.MaxLife")].Value != int64(28) {
		t.Fatal("inline values wrong")
	}
	if g.Entries[gamedata.StageKey].Value != "LostWood_Child" {
		t.Fatalf("String64 = %v", g.Entries[gamedata.StageKey].Value)
	}
	if arr := g.Entries[0x40772671].Value.([]gamedata.Value); len(arr) != 3 || arr[1] != true || arr[0] != false {
		t.Fatalf("BoolArray = %v", arr)
	}
	if !g.Bool64[testutil.Skulltula] || len(g.Bool64) != 1 {
		t.Fatal("64-bit keys wrong")
	}
	if _, err := gamedata.ParseGameData([]byte("not a save at all, really not one")); err == nil {
		t.Fatal("garbage parsed")
	}
}

func rule(t *testing.T, js string) gamedata.Rule {
	var r gamedata.Rule
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRules(t *testing.T) {
	s := &testutil.Save{Bools: map[uint32]bool{gamedata.Murmur3("A"): true, gamedata.Murmur3("B"): false}, Ints: map[uint32]int32{gamedata.Murmur3("N"): 3, gamedata.Murmur3("Z"): 0},
		Enums: map[uint32]uint32{gamedata.Murmur3("E"): gamedata.Murmur3("Complete")}, Strings: map[uint32]string{},
		BoolArrs: map[uint32][]bool{gamedata.Murmur3("Arr"): {false, true}}}
	s.SetB64(42, true)
	g, err := gamedata.ParseGameData(s.Encode())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]gamedata.State{
		`{"name":"A"}`: gamedata.Yes, `{"name":"B"}`: gamedata.No, `{"name":"Missing"}`: gamedata.Unknown,
		`{"name":"N","gte":3}`: gamedata.Yes, `{"name":"N","gte":4}`: gamedata.No, `{"name":"N","lte":2}`: gamedata.No,
		`{"name":"Z","eq":0}`: gamedata.Yes, `{"name":"A","eq":true}`: gamedata.Yes, `{"name":"A","eq":1}`: gamedata.No, // JS ===
		`{"name":"E","eq":"Complete"}`: gamedata.Yes, `{"name":"E","in":["Step","Complete"]}`: gamedata.Yes,
		`{"name":"Arr","index":1}`: gamedata.Yes, `{"name":"Arr","index":0}`: gamedata.No, `{"name":"Arr","index":5}`: gamedata.Unknown,
		`{"b64":"0x2A"}`: gamedata.Yes, `{"b64":"0x2B"}`: gamedata.No,
		`{"any":[{"name":"B"},{"name":"A"}]}`: gamedata.Yes, `{"any":[{"name":"B"},{"name":"Missing"}]}`: gamedata.Unknown,
		`{"all":[{"name":"A"},{"name":"B"}]}`: gamedata.No, `{"all":[{"name":"A"},{"name":"Missing"}]}`: gamedata.Unknown,
		`{"count":[{"name":"A"},{"name":"B"},{"name":"N"}],"gte":2}`: gamedata.Yes,
		`{"count":[{"name":"A"},{"name":"B"}],"gte":2}`:              gamedata.No,
		`{"sum":["N","A"],"gte":4}`:                                  gamedata.Yes, `{"always":true}`: gamedata.Yes,
		`{"key":"0x` + fmt.Sprintf("%08X", gamedata.Murmur3("A")) + `"}`: gamedata.Yes,
	}
	for js, want := range cases {
		if got := rule(t, js).Evaluate(g); got != want {
			t.Errorf("%s = %s, want %s", js, got, want)
		}
	}
}
