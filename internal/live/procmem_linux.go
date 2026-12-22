//go:build linux

package live

// Linux access to the game's memory: /proc/<pid>/mem, read-only, and
// /proc/<pid>/maps to know what is mapped. With the usual Yama setting
// (kernel.yama.ptrace_scope = 1) a process may only read the memory of its
// own Descendants, which is why the companion starts the game itself (see
// launcher.go): nothing has to be changed in the system.

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

type ProcMem struct {
	f *os.File
}

func Open(pid int) (*ProcMem, error) {
	f, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid)) // O_RDONLY: never written
	if err != nil {
		return nil, err
	}
	return &ProcMem{f}, nil
}

// ProcessExe: the program a process runs now ("" if it can't be told).
func ProcessExe(pid int) string {
	exe, _ := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	return exe
}

func (m *ProcMem) Read(addr uint64, n int) []byte {
	if n <= 0 || addr > 1<<62 {
		return nil
	}
	b := make([]byte, n)
	got, err := m.f.ReadAt(b, int64(addr))
	if err != nil && got < n {
		return nil
	}
	return b
}

func (m *ProcMem) Close() {
	if err := m.f.Close(); err != nil {
		log.Printf("closing the game's memory: %v", err)
	}
}

// ReadableRegions: the process's readable private/anonymous mappings of at
// least minSize bytes (the guest memory; file-backed libraries are left out).
func ReadableRegions(pid int, minSize uint64) []Region {
	f, err := os.Open(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose on close
	var out []Region
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 5 || !strings.HasPrefix(fields[1], "r") {
			continue
		}
		if len(fields) >= 6 && strings.HasPrefix(fields[5], "/") && !strings.HasPrefix(fields[5], "/dev/shm") && !strings.HasPrefix(fields[5], "/memfd") {
			continue // a library or a mapped file
		}
		a, b, ok := strings.Cut(fields[0], "-")
		if !ok {
			continue
		}
		lo, err1 := strconv.ParseUint(a, 16, 64)
		hi, err2 := strconv.ParseUint(b, 16, 64)
		if err1 != nil || err2 != nil || hi-lo < minSize {
			continue
		}
		out = append(out, Region{lo, hi})
	}
	return out
}

// Descendants: pid and every process below it.
func Descendants(pid int) []int {
	children := map[int][]int{}
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		p, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p))
		if err != nil {
			continue
		}
		// "pid (comm) state ppid ...": comm may hold spaces, so cut at the last ")"
		s := string(b)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		f := strings.Fields(s[i+1:])
		if len(f) < 2 {
			continue
		}
		pp, _ := strconv.Atoi(f[1])
		children[pp] = append(children[pp], p)
	}
	out := []int{pid}
	for i := 0; i < len(out); i++ {
		out = append(out, children[out[i]]...)
	}
	return out
}

// BiggestProcess: the descendant using the most memory, which is the game
// itself (not an AppImage wrapper or a shell around it).
func BiggestProcess(root int) int {
	best, bestRSS := 0, -1
	for _, p := range Descendants(root) {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/statm", p))
		if err != nil {
			continue
		}
		f := strings.Fields(string(b))
		if len(f) < 2 {
			continue
		}
		if rss, _ := strconv.Atoi(f[1]); rss > bestRSS {
			best, bestRSS = p, rss
		}
	}
	return best
}
