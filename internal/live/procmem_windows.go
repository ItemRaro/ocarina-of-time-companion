//go:build windows

package live

// Windows access to the game's memory, read-only: OpenProcess with
// PROCESS_VM_READ, ReadProcessMemory, VirtualQueryEx for what is mapped,
// a Toolhelp snapshot for the process tree. Nothing is ever written.

import (
	"fmt"
	"log"
	"unsafe"

	"golang.org/x/sys/windows"
)

// VirtualQueryEx's region types (MEMORY_BASIC_INFORMATION.Type).
const (
	memPrivate = 0x20000
	memMapped  = 0x40000
)

type ProcMem struct {
	h windows.Handle
}

const access = windows.PROCESS_VM_READ | windows.PROCESS_QUERY_INFORMATION | windows.PROCESS_QUERY_LIMITED_INFORMATION

func Open(pid int) (*ProcMem, error) {
	h, err := windows.OpenProcess(access, false, uint32(pid))
	if err != nil {
		return nil, fmt.Errorf("OpenProcess %d: %w", pid, err)
	}
	return &ProcMem{h}, nil
}

// ProcessExe: the program a process runs now ("" if it can't be told).
func ProcessExe(pid int) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(h) }()
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func (m *ProcMem) Read(addr uint64, n int) []byte {
	if n <= 0 || addr > 1<<62 {
		return nil
	}
	b := make([]byte, n)
	var got uintptr
	if err := windows.ReadProcessMemory(m.h, uintptr(addr), &b[0], uintptr(n), &got); err != nil || int(got) < n {
		return nil
	}
	return b
}

func (m *ProcMem) Close() {
	if err := windows.CloseHandle(m.h); err != nil {
		log.Printf("closing the game's memory: %v", err)
	}
}

// ReadableRegions: the process's committed, readable private or mapped
// memory (the guest memory; loaded modules are left out), merged where
// contiguous, of at least minSize bytes.
func ReadableRegions(pid int, minSize uint64) []Region {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var out []Region
	var mbi windows.MemoryBasicInformation
	for addr := uintptr(0); ; {
		if err := windows.VirtualQueryEx(h, addr, &mbi, unsafe.Sizeof(mbi)); err != nil {
			break
		}
		lo, hi := uint64(mbi.BaseAddress), uint64(mbi.BaseAddress)+uint64(mbi.RegionSize)
		if mbi.State == windows.MEM_COMMIT && readable(mbi.Protect) && (mbi.Type == memPrivate || mbi.Type == memMapped) {
			if n := len(out); n > 0 && out[n-1].hi == lo {
				out[n-1].hi = hi
			} else {
				out = append(out, Region{lo, hi})
			}
		}
		if hi <= uint64(addr) {
			break
		}
		addr = uintptr(hi)
	}
	big := out[:0]
	for _, r := range out {
		if r.hi-r.lo >= minSize {
			big = append(big, r)
		}
	}
	return big
}

func readable(protect uint32) bool {
	if protect&(windows.PAGE_GUARD|windows.PAGE_NOACCESS) != 0 {
		return false
	}
	return protect&(windows.PAGE_READONLY|windows.PAGE_READWRITE|windows.PAGE_WRITECOPY|
		windows.PAGE_EXECUTE_READ|windows.PAGE_EXECUTE_READWRITE|windows.PAGE_EXECUTE_WRITECOPY) != 0
}

type process struct{ pid, parent int }

func processes() []process {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var out []process
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		out = append(out, process{int(e.ProcessID), int(e.ParentProcessID)})
	}
	return out
}

// Descendants: pid and everything it started, children first.
func Descendants(pid int) []int {
	children := map[int][]int{}
	for _, p := range processes() {
		if p.pid != p.parent { // the idle process is its own parent
			children[p.parent] = append(children[p.parent], p.pid)
		}
	}
	out := []int{pid}
	seen := map[int]bool{pid: true}
	for i := 0; i < len(out); i++ {
		for _, c := range children[out[i]] {
			if !seen[c] { // Windows reuses pids: a reused one may look like a child of a child
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

var getProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// processMemoryCounters: PROCESS_MEMORY_COUNTERS.
type processMemoryCounters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

func workingSet(pid int) (uint64, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var c processMemoryCounters
	c.cb = uint32(unsafe.Sizeof(c))
	if r, _, _ := getProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); r == 0 {
		return 0, false
	}
	return uint64(c.WorkingSetSize), true
}

// BiggestProcess: the descendant using the most memory, which is the game
// itself (not a launcher or a crash watcher next to it).
func BiggestProcess(root int) int {
	best, bestSet := 0, uint64(0)
	for _, p := range Descendants(root) {
		if ws, ok := workingSet(p); ok && (best == 0 || ws > bestSet) {
			best, bestSet = p, ws
		}
	}
	if best == 0 {
		return root
	}
	return best
}
