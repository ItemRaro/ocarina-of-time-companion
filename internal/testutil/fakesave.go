// Package testutil: a fake progress.sav encoder (the inverse of
// gamedata.ParseGameData), a fake game keeping the live tables in its memory
// the way Boomerang documents the game's, and small test helpers.
package testutil

// Test helpers: a save encoder (the inverse of ParseGameData) and a fake game
// memory laid out the way Boomerang documents the game's live tables.

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"sort"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
)

type Save struct {
	Bools    map[uint32]bool
	Ints     map[uint32]int32
	Enums    map[uint32]uint32
	Strings  map[uint32]string // String64
	B64      []uint64          // set 64-bit keys
	AllB64   []uint64          // every placed object (the live table lists them all)
	BoolArrs map[uint32][]bool
}

// NewSave: enough records of each type for the live table search (it
// wants at least 2000 Bools, 200 Ints, 30 Enums and 1000 placed objects).
func NewSave() *Save {
	r := rand.New(rand.NewSource(7))
	s := &Save{Bools: map[uint32]bool{}, Ints: map[uint32]int32{}, Enums: map[uint32]uint32{},
		Strings: map[uint32]string{}, BoolArrs: map[uint32][]bool{}}
	for len(s.Bools) < 2500 {
		s.Bools[r.Uint32()|1] = r.Intn(3) == 0
	}
	for len(s.Ints) < 300 {
		s.Ints[r.Uint32()|1] = int32(r.Intn(50))
	}
	for len(s.Enums) < 40 {
		s.Enums[r.Uint32()|1] = r.Uint32()
	}
	for len(s.Strings) < 6 {
		s.Strings[r.Uint32()|1] = fmt.Sprintf("Text%d", len(s.Strings))
	}
	seen := map[uint64]bool{}
	for len(s.AllB64) < 1500 {
		k := r.Uint64() | 1
		if !seen[k] {
			seen[k] = true
			s.AllB64 = append(s.AllB64, k)
		}
	}
	return s
}

func (s *Save) SetB64(k uint64, on bool) {
	found := false
	for _, x := range s.AllB64 {
		found = found || x == k
	}
	if !found {
		s.AllB64 = append(s.AllB64, k)
	}
	var out []uint64
	for _, x := range s.B64 {
		if x != k {
			out = append(out, x)
		}
	}
	if on {
		out = append(out, k)
	}
	s.B64 = out
}

func sortedKeys[V any](m map[uint32]V) []uint32 {
	keys := make([]uint32, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

// Encode a progress.sav: sections Bool(0), BoolArray(1), Int(2), Enum(6),
// String64(16), Bool64bitKey(32).
func (s *Save) Encode() []byte {
	le := binary.LittleEndian
	type rec struct{ hash, value uint32 }
	var recs []rec
	var data []byte
	type pending struct {
		at   int // record index whose value is a data offset
		blob []byte
	}
	var blobs []pending
	for _, h := range sortedKeys(s.Bools) {
		v := uint32(0)
		if s.Bools[h] {
			v = 1
		}
		recs = append(recs, rec{h, v})
	}
	recs = append(recs, rec{0, 1})
	for _, h := range sortedKeys(s.BoolArrs) {
		bits := s.BoolArrs[h]
		blob := make([]byte, 4+(len(bits)+31)/32*4)
		le.PutUint32(blob, uint32(len(bits)))
		for i, b := range bits {
			if b {
				blob[4+i/32*4+(i%32)/8] |= 1 << (i % 8)
			}
		}
		blobs = append(blobs, pending{len(recs), blob})
		recs = append(recs, rec{h, 0})
	}
	recs = append(recs, rec{0, 2})
	for _, h := range sortedKeys(s.Ints) {
		recs = append(recs, rec{h, uint32(s.Ints[h])})
	}
	recs = append(recs, rec{0, 6})
	for _, h := range sortedKeys(s.Enums) {
		recs = append(recs, rec{h, s.Enums[h]})
	}
	recs = append(recs, rec{0, 16})
	for _, h := range sortedKeys(s.Strings) {
		blob := make([]byte, 64)
		copy(blob, s.Strings[h])
		blobs = append(blobs, pending{len(recs), blob})
		recs = append(recs, rec{h, 0})
	}
	recs = append(recs, rec{0, 32})
	keys := append([]uint64(nil), s.B64...)
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	kb := make([]byte, 8*len(keys))
	for i, k := range keys {
		le.PutUint64(kb[i*8:], k)
	}
	b64Rec := len(recs)
	recs = append(recs, rec{0xB64B64B6, 0})
	dataStart := 0x28 + 8*len(recs)
	for _, p := range blobs {
		recs[p.at].value = uint32(dataStart + len(data))
		data = append(data, p.blob...)
	}
	if len(keys) > 0 {
		recs[b64Rec].value = uint32(dataStart + len(data))
		data = append(data, kb...)
	}
	out := make([]byte, dataStart, dataStart+len(data))
	le.PutUint32(out, gamedata.SaveMagic)
	le.PutUint32(out[4:], 0x002d80eb)
	le.PutUint32(out[8:], uint32(dataStart))
	for i, r := range recs {
		le.PutUint32(out[0x28+i*8:], r.hash)
		le.PutUint32(out[0x2c+i*8:], r.value)
	}
	return append(out, data...)
}

// Tables: the game's live tables for this state, as one block of memory
// (index map, then the record array, per type; then the 64-bit-key table).
// Returns the block and the offset of the Bool records.
func (s *Save) Tables() ([]byte, int) {
	le := binary.LittleEndian
	// One allocation, never grown: append reallocations would leave stale
	// partial copies of the tables in the fake game's heap for the search to find.
	mem := make([]byte, 0, 4<<20)
	pad := func(n int) { mem = append(mem, make([]byte, n)...) }
	pad(4096)
	boolAt := 0
	section := func(vtable uint64, stride, valueOffset int, keys []uint32, put func(rec []byte, h uint32)) {
		// index map {u32 hash, u32 index}, in a shuffled order like a hash map
		order := rand.New(rand.NewSource(int64(vtable))).Perm(len(keys))
		for _, i := range order {
			e := make([]byte, 8)
			le.PutUint32(e, keys[i])
			le.PutUint32(e[4:], uint32(i))
			mem = append(mem, e...)
		}
		pad(64)
		if vtable == 0x7100_0018 {
			boolAt = len(mem)
		}
		for _, h := range keys {
			rec := make([]byte, stride)
			le.PutUint64(rec, vtable)
			put(rec[valueOffset:], h)
			mem = append(mem, rec...)
		}
		pad(256)
	}
	section(0x7100_0018, 0x18, 0x16, sortedKeys(s.Bools), func(v []byte, h uint32) {
		if s.Bools[h] {
			v[0] = 1
		}
	})
	section(0x7100_0028, 0x28, 0x1c, sortedKeys(s.Ints), func(v []byte, h uint32) { le.PutUint32(v, uint32(s.Ints[h])) })
	section(0x7100_0038, 0x38, 0x1c, sortedKeys(s.Enums), func(v []byte, h uint32) { le.PutUint32(v, s.Enums[h]) })
	section(0x7100_0108, 0x108, 0x74, sortedKeys(s.Strings), func(v []byte, h uint32) { copy(v[:64], s.Strings[h]) })
	all := append([]uint64(nil), s.AllB64...)
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	set := map[uint64]bool{}
	for _, k := range s.B64 {
		set[k] = true
	}
	for _, k := range all {
		e := make([]byte, 16)
		le.PutUint64(e, k)
		e[8] = 0x18
		if set[k] {
			e[12] = 1
		}
		mem = append(mem, e...)
	}
	pad(4096)
	if cap(mem) != 4<<20 {
		panic("fake tables outgrew their block")
	}
	return mem, boolAt
}

// Mem: a block of memory at a host address.
type Mem struct {
	Base uint64
	Buf  []byte
}

func (m *Mem) Read(addr uint64, n int) []byte {
	if addr < m.Base || addr+uint64(n) > m.Base+uint64(len(m.Buf)) {
		// a partly mapped read: return what is mapped, zero the rest (like the
		// real reader's window), or nil when none of it is
		lo, hi := max(addr, m.Base), min(addr+uint64(n), m.Base+uint64(len(m.Buf)))
		if lo >= hi {
			return nil
		}
		out := make([]byte, n)
		copy(out[lo-addr:], m.Buf[lo-m.Base:hi-m.Base])
		return out
	}
	return append([]byte(nil), m.Buf[addr-m.Base:addr-m.Base+uint64(n)]...)
}
