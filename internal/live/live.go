// Package live finds and reads the game's progress tables in its memory,
// read-only, through /proc/<pid>/mem.
package live

// Live progress from the running game's memory, read-only. Port of Boomerang
// Tracker's src/gamedata/live.ts (docs/live-memory.md there): the game keeps
// the same GameData store that saves are written from, one record array per
// value type, each record starting with its type's vtable, evenly spaced:
//
//	Bool  stride 0x18, value u8  at +0x16
//	Int   stride 0x28, value i32 at +0x1C
//	Enum  stride 0x38, value u32 at +0x1C
//
// with a {u32 key hash, u32 record index} map right before each array, and a
// sorted table of {u64 key, class, value at +12} for the 64-bit keys. The
// newest save is the reference: tables are only trusted when they agree with it.

import (
	"bytes"
	"encoding/binary"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
)

type Mem interface {
	// Read len bytes at a host address; nil if it can't be read.
	Read(addr uint64, n int) []byte
}

type typeLayout struct {
	Type        string
	Stride      int
	ValueOffset int
	MinRecords  int
	Optional    bool
}

var layouts = []typeLayout{
	{"Bool", 0x18, 0x16, 2000, false},
	{"Int", 0x28, 0x1c, 200, false},
	{"Enum", 0x38, 0x1c, 30, false},
	{"String64", 0x108, 0x74, 5, true}, // only for the current area
}

const (
	b64Stride  = 16
	b64Value   = 12
	b64Min     = 1000
	vtableLow  = 1
	vtableHigh = 0x1_0000_0000 // the recomps' guest code pointers are small
)

// Where Hookshot (Windows v2.1.0), Longshot and Triforce kept the Bool table:
// tried first, then the heap is swept.
var DefaultHints = []uint64{0x1010_99f4_f418, 0x1010_7eea_f418, 0x1010_8bda_f418}

const heapLow, heapHigh = 0x1010_0000_0000, 0x1011_c000_0000

type recordTable struct {
	Type   string
	Start  uint64
	Count  int
	Index  map[uint32]int
	Vtable uint64
}

type Tables struct {
	Records  []recordTable
	B64Start uint64
	B64Count int
}

var le = binary.LittleEndian

type run struct {
	start  uint64
	count  int
	offset int
}

// findRecordRuns: runs of records starting with the same 8-byte guest code
// pointer, stride apart.
func findRecordRuns(buf []byte, base uint64, stride, minRecords int) []run {
	var out []run
	last := len(buf) - 8
	for o := 0; o+stride*2 <= last; o += 8 {
		p := le.Uint64(buf[o:])
		if p < vtableLow || p >= vtableHigh {
			continue
		}
		if le.Uint64(buf[o+stride:]) != p || le.Uint64(buf[o+stride*2:]) != p {
			continue
		}
		s := o
		for s-stride >= 0 && le.Uint64(buf[s-stride:]) == p {
			s -= stride
		}
		n := 0
		for e := s; e <= last && le.Uint64(buf[e:]) == p; e += stride {
			n++
		}
		if n >= minRecords {
			out = append(out, run{base + uint64(s), n, s})
		}
		o = s + n*stride - 8
	}
	return out
}

func readIndexMap(buf []byte, end, count int, wanted map[uint32]bool) map[uint32]int {
	index := map[uint32]int{}
	lo := max(0, end-max(count*128, 64<<10))
	for o := (end &^ 7) - 8; o >= lo; o -= 8 {
		h := le.Uint32(buf[o:])
		if !wanted[h] {
			continue
		}
		if _, seen := index[h]; seen {
			continue
		}
		if i := int(le.Uint32(buf[o+4:])); i < count {
			index[h] = i
		}
	}
	return index
}

func findB64Runs(buf []byte, base uint64) []run {
	var out []run
	for o := 0; o+b64Stride*2 <= len(buf); o += 8 {
		n, prev, e := 0, uint64(0), o
		for e+b64Stride <= len(buf) {
			k := le.Uint64(buf[e:])
			if k == 0 || (n > 0 && k <= prev) {
				break
			}
			prev = k
			n++
			e += b64Stride
		}
		if n >= b64Min {
			out = append(out, run{base + uint64(o), n, o})
			o = e - 8
		}
	}
	return out
}

func liveValue(buf []byte, at int, t string) gamedata.Value {
	switch t {
	case "Bool":
		return buf[at] != 0
	case "Int":
		return int64(int32(le.Uint32(buf[at:])))
	case "String64":
		s := buf[at : at+64]
		if z := bytes.IndexByte(s, 0); z >= 0 {
			s = s[:z]
		}
		return string(s)
	}
	return int64(le.Uint32(buf[at:])) // Enum
}

func sameValue(a, b gamedata.Value) bool { return a == b }

// Locate the live tables within window bytes either side of hint.
func Locate(mem Mem, ref *gamedata.GameData, hint uint64, window int) *Tables {
	lo := uint64(0)
	if hint > uint64(window) {
		lo = hint - uint64(window)
	}
	buf := readWindow(mem, lo, window*2)
	if buf == nil {
		return nil
	}
	byType := map[string]map[uint32]gamedata.Value{}
	for h, e := range ref.Entries {
		if byType[e.Type] == nil {
			byType[e.Type] = map[uint32]gamedata.Value{}
		}
		byType[e.Type][h] = e.Value
	}
	t := &Tables{}
	for _, L := range layouts {
		refs := byType[L.Type]
		if len(refs) == 0 {
			if L.Optional {
				continue
			}
			return nil
		}
		wanted := make(map[uint32]bool, len(refs))
		for h := range refs {
			wanted[h] = true
		}
		var best *recordTable
		bestScore := -1.0
		for _, r := range findRecordRuns(buf, lo, L.Stride, L.MinRecords) {
			index := readIndexMap(buf, r.offset, r.count, wanted)
			if float64(len(index)) < float64(len(wanted))*0.9 {
				continue
			}
			agree := 0
			for h, i := range index {
				if sameValue(liveValue(buf, r.offset+i*L.Stride+L.ValueOffset, L.Type), refs[h]) {
					agree++
				}
			}
			if score := float64(agree) / float64(len(index)); score > bestScore {
				bestScore = score
				best = &recordTable{L.Type, r.start, r.count, index, le.Uint64(buf[r.offset:])}
			}
		}
		if best == nil {
			if L.Optional {
				continue
			}
			return nil
		}
		t.Records = append(t.Records, *best)
	}
	// 64-bit keys: the table holding the most of the save's set keys (on a new
	// file every run ties: the real table lists every placed object, take the longest).
	bestHits := -1
	for _, r := range findB64Runs(buf, lo) {
		keys := make(map[uint64]bool, r.count)
		for j := 0; j < r.count; j++ {
			keys[le.Uint64(buf[r.offset+j*b64Stride:])] = true
		}
		hits := 0
		for k := range ref.Bool64 {
			if keys[k] {
				hits++
			}
		}
		if hits > bestHits || (hits == bestHits && r.count > t.B64Count) {
			bestHits, t.B64Start, t.B64Count = hits, r.start, r.count
		}
	}
	if t.B64Count == 0 || (len(ref.Bool64) > 0 && float64(bestHits) < float64(len(ref.Bool64))*0.9) {
		return nil
	}
	return t
}

func readWindow(mem Mem, lo uint64, n int) []byte {
	const chunk = 4 << 20
	out := make([]byte, n)
	any := false
	for o := 0; o < n; o += chunk {
		if b := mem.Read(lo+uint64(o), min(chunk, n-o)); b != nil {
			copy(out[o:], b)
			any = true
		}
	}
	if !any {
		return nil
	}
	return out
}

// LiveRead: the reference save with every Bool, Int and Enum value and the
// 64-bit key set replaced by what the game has right now.
type Read struct {
	Data        *gamedata.GameData
	Fingerprint string
	Stage       string
	Matches     bool // same playthrough as the save, and in game
}

func ReadTables(mem Mem, t *Tables, ref *gamedata.GameData) *Read {
	raws := make([][]byte, len(t.Records))
	for n, r := range t.Records {
		L := layoutOf(r.Type)
		b := mem.Read(r.Start, r.Count*L.Stride)
		// Moved or freed: the records no longer start with the type's pointer.
		if b == nil || le.Uint64(b) != r.Vtable || le.Uint64(b[(r.Count-1)*L.Stride:]) != r.Vtable {
			return nil
		}
		raws[n] = b
	}
	kb := mem.Read(t.B64Start, t.B64Count*b64Stride)
	if kb == nil {
		return nil
	}
	g := &gamedata.GameData{Entries: make(map[uint32]gamedata.Entry, len(ref.Entries)), Bool64: map[uint64]bool{}}
	for h, e := range ref.Entries {
		g.Entries[h] = e
	}
	var fp bytes.Buffer
	refTrue, keptTrue := 0, 0
	out := &Read{Data: g}
	for n, r := range t.Records {
		L := layoutOf(r.Type)
		b := raws[n]
		for h, i := range r.Index {
			prev, ok := ref.Entries[h]
			if !ok || prev.Type != r.Type {
				continue
			}
			v := liveValue(b, i*L.Stride+L.ValueOffset, r.Type)
			if r.Type == "Bool" && prev.Value == true {
				refTrue++
				if v == true {
					keptTrue++
				}
			}
			g.Entries[h] = gamedata.Entry{Type: r.Type, Value: v}
			if h == gamedata.StageKey {
				out.Stage, _ = v.(string)
			}
		}
		switch r.Type {
		case "Bool":
			for i := 0; i < r.Count; i++ {
				fp.WriteByte(b[i*L.Stride+L.ValueOffset])
			}
		case "Enum", "String64":
			for _, i := range r.Index {
				fp.Write(b[i*L.Stride+L.ValueOffset : i*L.Stride+L.ValueOffset+4])
			}
		}
	}
	resettable := map[uint64]bool{}
	for j := 0; j < t.B64Count; j++ {
		o := j * b64Stride
		k := le.Uint64(kb[o:])
		if kb[o+b64Value] == 1 {
			g.Bool64[k] = true
		}
		// Class bit 0x40: flags the game clears again later (respawning objects).
		if kb[o+8]&0x40 != 0 {
			resettable[k] = true
		}
		fp.WriteByte(kb[o+b64Value])
	}
	lost := 0
	for k := range ref.Bool64 {
		if !g.Bool64[k] && !resettable[k] {
			lost++
		}
	}
	kept := 1.0
	if refTrue > 0 {
		kept = float64(keptTrue) / float64(refTrue)
	}
	// Progress only grows: nearly everything set in the save must still be set
	// (at the title screen or in another file, most of it isn't).
	out.Matches = kept >= 0.9 && lost <= 3
	out.Fingerprint = fp.String()
	return out
}

func layoutOf(t string) typeLayout {
	for _, L := range layouts {
		if L.Type == t {
			return L
		}
	}
	return typeLayout{}
}
