package live

import (
	"os"
	"testing"
	"unsafe"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

const testBase = 0x1010_0000_0000

func TestLocateAndReadTables(t *testing.T) {
	s := testutil.CheckedSave()
	ref, _ := gamedata.ParseGameData(s.Encode())
	tables, boolAt := s.Tables()
	mem := &testutil.Mem{Base: testBase, Buf: tables}
	lt := Locate(mem, ref, testBase+uint64(boolAt), 4<<20)
	if lt == nil {
		t.Fatal("tables not found")
	}
	if lt.Records[0].Start != testBase+uint64(boolAt) || len(lt.Records) != 4 || lt.B64Count != len(s.AllB64) {
		t.Fatalf("found %+v", lt)
	}
	r := ReadTables(mem, lt, ref)
	if r == nil || !r.Matches || r.Stage != "LostWood_Child" {
		t.Fatalf("live read: %+v", r)
	}
	// Picked up in game, not saved yet
	s.Bools[gamedata.Murmur3(testutil.HeartPiece)] = true
	s.SetB64(0x1234, true)
	tables, _ = s.Tables()
	copy(mem.Buf, tables)
	r2 := ReadTables(mem, lt, ref)
	if r2.Data.Entries[gamedata.Murmur3(testutil.HeartPiece)].Value != true || !r2.Data.Bool64[0x1234] || r2.Fingerprint == r.Fingerprint {
		t.Fatal("live change not seen")
	}
	// Another file loaded: most of what the save has set is gone
	other := testutil.CheckedSave()
	for h := range other.Bools {
		other.Bools[h] = false
	}
	other.B64 = nil
	tables, _ = other.Tables()
	copy(mem.Buf, tables)
	if r3 := ReadTables(mem, lt, ref); r3 == nil || r3.Matches {
		t.Fatal("another file counted as this playthrough")
	}
	// Tables gone (freed): ReadTables says so
	copy(mem.Buf, make([]byte, len(mem.Buf)))
	if ReadTables(mem, lt, ref) != nil {
		t.Fatal("read from freed tables")
	}
}

func TestSweepFindsTablesAnywhere(t *testing.T) {
	s := testutil.CheckedSave()
	ref, _ := gamedata.ParseGameData(s.Encode())
	tables, _ := s.Tables()
	block := make([]byte, 300<<20)
	copy(block[211<<20:], tables)
	base := uint64(0x7f00_0000_0000)
	mem := &testutil.Mem{Base: base, Buf: block}
	for _, h := range DefaultHints {
		if Locate(mem, ref, h, 4<<20) != nil {
			t.Fatal("found at a hint that isn't there")
		}
	}
	var lt *Tables
	for _, w := range SweepPlan([]Region{{base, base + uint64(len(block))}, {0x1000, 0x2000}}) {
		if lt = Locate(mem, ref, w.At, w.Half); lt != nil {
			break
		}
	}
	if lt == nil {
		t.Fatal("sweep missed the tables")
	}
}

func TestProcMemReadsOnlyWhatItMayRead(t *testing.T) {
	m, err := Open(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	buf := []byte("progress tables live here")
	got := m.Read(uint64(uintptr(unsafe.Pointer(&buf[0]))), len(buf))
	if string(got) != string(buf) {
		t.Fatalf("read %q", got)
	}
	if m.Read(8, 16) != nil {
		t.Fatal("an unmapped address read as data")
	}
	if len(ReadableRegions(os.Getpid(), 1)) == 0 {
		t.Fatal("no regions in /proc/self/maps")
	}
}
