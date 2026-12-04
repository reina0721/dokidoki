package identifier

import (
	"slices"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
)

// MaxVideoID is the maximum safe positive int64 videoId (fits JS safe integer and 48-bit shortcode).
const MaxVideoID int64 = (1 << 48) - 1

// NewVideoUUID allocates an immutable lowercase RFC 9562 UUIDv7 internal primary key (Decision D4).
func NewVideoUUID() (string, error) {
	return entropy.UUIDv7(nil)
}

// Interval represents an inclusive [Start, End] reserved/skipped range of sequential video IDs.
type Interval struct {
	Start int64
	End   int64
}

// IDJumpPolicy maps a candidate sequential videoId to the next eligible ID in O(log K) in memory.
type IDJumpPolicy interface {
	NextEligible(candidate int64) int64
}

// JumpTable holds a lock-free atomic snapshot of sorted, merged reserved intervals.
// By default it is empty (zero hardcoded skips).
type JumpTable struct {
	snapshot atomic.Pointer[[]Interval]
}

func NewJumpTable(intervals ...Interval) *JumpTable {
	jt := &JumpTable{}
	jt.Replace(intervals)
	return jt
}

func (jt *JumpTable) Replace(raw []Interval) {
	merged := normalizeIntervals(raw)
	jt.snapshot.Store(&merged)
}

func (jt *JumpTable) NextEligible(candidate int64) int64 {
	if candidate < 1 {
		candidate = 1
	}
	if jt == nil {
		return candidate
	}
	ptr := jt.snapshot.Load()
	if ptr == nil || len(*ptr) == 0 {
		return candidate
	}
	intervals := *ptr
	lo, hi := 0, len(intervals)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if intervals[mid].End < candidate {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(intervals) && candidate >= intervals[lo].Start && candidate <= intervals[lo].End {
		return intervals[lo].End + 1
	}
	return candidate
}

func normalizeIntervals(raw []Interval) []Interval {
	valid := make([]Interval, 0, len(raw))
	for _, iv := range raw {
		if iv.End < 1 {
			continue
		}
		if iv.Start < 1 {
			iv.Start = 1
		}
		if iv.Start > iv.End {
			iv.Start, iv.End = iv.End, iv.Start
		}
		valid = append(valid, iv)
	}
	if len(valid) == 0 {
		return nil
	}
	slices.SortFunc(valid, func(a, b Interval) int {
		if a.Start != b.Start {
			if a.Start < b.Start {
				return -1
			}
			return 1
		}
		if a.End < b.End {
			return -1
		}
		if a.End > b.End {
			return 1
		}
		return 0
	})
	merged := []Interval{valid[0]}
	for _, cur := range valid[1:] {
		last := &merged[len(merged)-1]
		if cur.Start <= last.End+1 {
			if cur.End > last.End {
				last.End = cur.End
			}
		} else {
			merged = append(merged, cur)
		}
	}
	return merged
}
