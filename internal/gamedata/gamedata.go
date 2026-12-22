// Package gamedata reads the Switch 2 remake's GameData saves (progress.sav)
// and evaluates the save-mapping rules on them.
package gamedata

// GameData save containers (progress.sav), as written by the Switch 2 Ocarina
// of Time remake. Port of Boomerang Tracker's src/gamedata/parser.ts; the
// layout is documented in its docs/save-format.md:
//
//	0x00 u32 magic 0x01020304
//	0x04 u32 format version
//	0x08 u32 end of the record table = start of the data area
//	0x28..   8-byte records (u32 hash, u32 value), grouped by type. A record
//	         with hash 0 starts a section; its value is the type id of the
//	         records that follow. Inline types keep the value in the record,
//	         the others store an offset into the data area.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
)

// SaveMagic starts every progress.sav.
const SaveMagic = 0x01020304

// StageKey: the String64 holding the current stage, e.g. "LostWood_Child".
const StageKey = 0x1d6189da

var typeNames = []string{
	"Bool", "BoolArray", "Int", "IntArray", "Float", "FloatArray", "Enum", "EnumArray",
	"Vector2", "Vector2Array", "Vector3", "Vector3Array",
	"String16", "String16Array", "String32", "String32Array", "String64", "String64Array",
	"Binary", "BinaryArray", "UInt", "UIntArray", "Int64", "Int64Array", "UInt64", "UInt64Array",
	"WString16", "WString16Array", "WString32", "WString32Array", "WString64", "WString64Array",
	"Bool64bitKey",
}

// Value is one of: bool, int64 (Int, Enum, UInt, Int64, UInt64 as int64 bits),
// float64, string, []Value, or nil for types the tracker never reads (vectors, binary).
type Value any

type Entry struct {
	Type  string
	Value Value
}

type GameData struct {
	Entries map[uint32]Entry
	// Bool64 holds the 64-bit keys that are set (placed objects: Gold
	// Skulltulas, heart pieces). Only set keys are stored in saves.
	Bool64 map[uint64]bool
}

func isInline(t string) bool {
	switch t {
	case "Bool", "Int", "Float", "Enum", "UInt":
		return true
	}
	return false
}

func elementSize(t string) int {
	switch t {
	case "IntArray", "FloatArray", "EnumArray", "UIntArray":
		return 4
	case "Vector2", "Vector2Array", "Int64", "Int64Array", "UInt64", "UInt64Array":
		return 8
	case "Vector3", "Vector3Array":
		return 12
	case "String16", "String16Array":
		return 16
	case "String32", "String32Array", "WString16", "WString16Array":
		return 32
	case "String64", "String64Array", "WString32", "WString32Array":
		return 64
	case "WString64", "WString64Array":
		return 128
	}
	return 0
}

// ParseGameData decodes a progress.sav. It fails only on a broken container;
// values it can't decode are left out.
func ParseGameData(b []byte) (*GameData, error) {
	if len(b) < 0x28 {
		return nil, fmt.Errorf("file too small (%d bytes)", len(b))
	}
	le := binary.LittleEndian
	if le.Uint32(b) != SaveMagic {
		return nil, errors.New("not a GameData file")
	}
	dataStart := int(le.Uint32(b[8:]))
	if dataStart < 0x28 || dataStart > len(b) || (dataStart-0x28)%8 != 0 {
		return nil, fmt.Errorf("bad data offset 0x%x", dataStart)
	}
	g := &GameData{Entries: map[uint32]Entry{}, Bool64: map[uint64]bool{}}
	typeID := uint32(0)
	for o := 0x28; o < dataStart; o += 8 {
		hash, raw := le.Uint32(b[o:]), le.Uint32(b[o+4:])
		if hash == 0 {
			if int(raw) >= len(typeNames) {
				return nil, fmt.Errorf("unknown type id %d at 0x%x", raw, o)
			}
			typeID = raw
			continue
		}
		t := typeNames[typeID]
		if isInline(t) {
			g.Entries[hash] = Entry{t, decodeInline(t, raw)}
			continue
		}
		off := int(raw)
		if t == "Bool64bitKey" {
			if off == 0 {
				continue // no keys set
			}
			for k := off; k+8 <= len(b) && off <= len(b); k += 8 {
				if key := le.Uint64(b[k:]); key != 0 {
					g.Bool64[key] = true
				}
			}
			continue
		}
		if v, ok := decodeAt(b, t, off); ok {
			g.Entries[hash] = Entry{t, v}
		}
	}
	return g, nil
}

func decodeInline(t string, v uint32) Value {
	switch t {
	case "Bool":
		return v != 0
	case "Int":
		return int64(int32(v))
	case "Float":
		return float64(math.Float32frombits(v))
	}
	return int64(v) // Enum (murmur3 of the value name), UInt
}

func decodeAt(b []byte, t string, off int) (Value, bool) {
	le := binary.LittleEndian
	in := func(n int) bool { return off >= 0 && n >= 0 && off+n <= len(b) }
	if !in(4) {
		return nil, false
	}
	switch t {
	case "BoolArray":
		count := int(le.Uint32(b[off:]))
		if !in(4 + (count+31)/32*4) {
			return nil, false
		}
		out := make([]Value, count)
		for i := range out {
			out[i] = (le.Uint32(b[off+4+i/32*4:])>>(i%32))&1 == 1
		}
		return out, true
	case "Binary", "BinaryArray":
		return nil, true // never read by the checklist
	}
	size := elementSize(t)
	if size == 0 {
		return nil, false
	}
	if len(t) > 5 && t[len(t)-5:] == "Array" {
		count := int(le.Uint32(b[off:]))
		if count < 0 || !in(4+count*size) {
			return nil, false
		}
		out := make([]Value, count)
		for i := range out {
			out[i] = readScalar(b[off+4+i*size:off+4+(i+1)*size], t)
		}
		return out, true
	}
	if !in(size) {
		return nil, false
	}
	return readScalar(b[off:off+size], t), true
}

func readScalar(s []byte, t string) Value {
	le := binary.LittleEndian
	switch t {
	case "IntArray":
		return int64(int32(le.Uint32(s)))
	case "FloatArray":
		return float64(math.Float32frombits(le.Uint32(s)))
	case "EnumArray", "UIntArray":
		return int64(le.Uint32(s))
	case "Int64", "Int64Array", "UInt64", "UInt64Array":
		return int64(le.Uint64(s))
	case "String16", "String16Array", "String32", "String32Array", "String64", "String64Array":
		return cString(s)
	case "WString16", "WString16Array", "WString32", "WString32Array", "WString64", "WString64Array":
		u := make([]uint16, 0, len(s)/2)
		for i := 0; i+1 < len(s); i += 2 {
			c := le.Uint16(s[i:])
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		return string(utf16.Decode(u))
	}
	return nil // vectors
}

// cString: text up to the first NUL. Saves mark a slot the game cleared with a
// leading NUL before the old text; that reads as "\0" + text, as Boomerang does.
func cString(s []byte) string {
	for i, c := range s {
		if c == 0 {
			if i == 0 {
				for _, r := range s[1:] {
					if r != 0 {
						return `\0` + cString(s[1:])
					}
				}
			}
			return string(s[:i])
		}
	}
	return string(s)
}

// Murmur3 is MurmurHash3 x86_32 with seed 0: the hash of key names and enum values.
func Murmur3(s string) uint32 {
	const c1, c2 = 0xcc9e2d51, 0x1b873593
	d := []byte(s)
	var h uint32
	n := len(d) &^ 3
	for i := 0; i < n; i += 4 {
		k := binary.LittleEndian.Uint32(d[i:])
		k *= c1
		k = k<<15 | k>>17
		k *= c2
		h ^= k
		h = h<<13 | h>>19
		h = h*5 + 0xe6546b64
	}
	var k uint32
	switch len(d) & 3 {
	case 3:
		k ^= uint32(d[n+2]) << 16
		fallthrough
	case 2:
		k ^= uint32(d[n+1]) << 8
		fallthrough
	case 1:
		k ^= uint32(d[n])
		k *= c1
		k = k<<15 | k>>17
		k *= c2
		h ^= k
	}
	h ^= uint32(len(d))
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}
