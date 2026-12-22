package live

import "sort"

// Region: a span of the game's address space, [lo, hi).
type Region struct{ lo, hi uint64 }

// SweepPlan: where to look for the tables, in order. The recomps map guest
// memory at a fixed host base (Windows: heap at 0x1010_0000_0000); whatever
// part of the heap range is mapped goes first, then every other big block,
// biggest first.
type SweepWindow struct {
	At   uint64
	Half int
}

const SweepHalf = 64 << 20

func SweepPlan(regions []Region) []SweepWindow {
	var heap, other []Region
	for _, r := range regions {
		if r.hi > heapLow && r.lo < heapHigh {
			heap = append(heap, Region{max(r.lo, heapLow), min(r.hi, heapHigh)})
		} else if r.hi-r.lo >= 16<<20 {
			other = append(other, r)
		}
	}
	sort.Slice(other, func(i, j int) bool { return other[i].hi-other[i].lo > other[j].hi-other[j].lo })
	var out []SweepWindow
	step := uint64(SweepHalf*2 - 8<<20)
	for _, r := range append(merge(heap), other...) {
		if r.hi-r.lo <= 2*SweepHalf {
			half := (r.hi - r.lo + 1) / 2
			out = append(out, SweepWindow{r.lo + half, int(half)})
			continue
		}
		for at := r.lo + SweepHalf; at-SweepHalf < r.hi; at += step {
			out = append(out, SweepWindow{at, SweepHalf})
		}
	}
	return out
}

func merge(rs []Region) []Region {
	sort.Slice(rs, func(i, j int) bool { return rs[i].lo < rs[j].lo })
	var out []Region
	for _, r := range rs {
		if n := len(out); n > 0 && r.lo <= out[n-1].hi+8<<20 {
			out[n-1].hi = max(out[n-1].hi, r.hi)
		} else {
			out = append(out, r)
		}
	}
	return out
}
