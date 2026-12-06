// Package jumppolicy implements a lock-free, O(1)/O(log K) hot-reloadable
// allocator skip engine backed by an atomic.Pointer immutable snapshot.
package jumppolicy

import (
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
)

const (
	defaultRepeatingMinDigits  = 3
	defaultSequentialMinDigits = 4
	defaultPalindromeMinDigits = 4
	maxJumpIterations          = 64
	maxSuffixDigits            = 12
)

// Interval represents an inclusive [Start, End] range of reserved or skipped numbers.
type Interval struct {
	Start int64
	End   int64
}

type suffixMatcher struct {
	mod    int64
	rem    int64
	minVal int64
}

// Snapshot is an immutable compiled jump table swapped atomically on rule hot-reload.
type Snapshot struct {
	intervals           []Interval
	checkRepeating      bool
	repeatingMinDigits  int
	checkSequential     bool
	sequentialMinDigits int
	checkPalindrome     bool
	palindromeMinDigits int
	suffixes            []suffixMatcher
}

// Engine executes zero-allocation, lock-free NextEligible checks inside allocation transactions.
type Engine struct {
	snapshot atomic.Pointer[Snapshot]
}

// NewEngine creates an Engine with an initial compiled snapshot.
func NewEngine(rules []api.SkipRule, vaultNumbers []int64) *Engine {
	e := &Engine{}
	e.ReplaceSnapshot(rules, vaultNumbers)
	return e
}

// ReplaceSnapshot compiles rules and vault numbers into an immutable Snapshot and swaps it atomically.
func (e *Engine) ReplaceSnapshot(rules []api.SkipRule, vaultNumbers []int64) {
	if e == nil {
		return
	}
	snap := compileSnapshot(rules, vaultNumbers)
	e.snapshot.Store(snap)
}

// NextEligible maps candidate to the next eligible positive ID in O(log K) + bounded O(1) arithmetic steps.
func (e *Engine) NextEligible(candidate int64) int64 {
	if candidate < 1 {
		candidate = 1
	}
	if e == nil {
		return candidate
	}
	snap := e.snapshot.Load()
	if snap == nil {
		return candidate
	}
	return snap.nextEligible(candidate)
}

// Matches reports whether candidate would be skipped by the current active snapshot.
func (e *Engine) Matches(candidate int64) bool {
	if candidate < 1 || e == nil {
		return false
	}
	snap := e.snapshot.Load()
	if snap == nil {
		return false
	}
	return snap.nextEligible(candidate) != candidate
}

// ValidateRules validates a set of skip rules before persisting or hot-reloading.
func ValidateRules(rules []api.SkipRule) error {
	var singleDigitMask uint16
	for _, r := range rules {
		if !api.ValidPatternType(r.PatternType) {
			return api.ErrInvalidInput
		}
		switch r.PatternType {
		case api.PatternRange:
			if r.Start < 1 || r.End < r.Start {
				return api.ErrInvalidInput
			}
		case api.PatternRepeating:
			if r.MinDigits != 0 && (r.MinDigits < 2 || r.MinDigits > 18) {
				return api.ErrInvalidInput
			}
		case api.PatternSequential:
			if r.MinDigits != 0 && (r.MinDigits < 3 || r.MinDigits > 10) {
				return api.ErrInvalidInput
			}
		case api.PatternPalindrome:
			if r.MinDigits != 0 && (r.MinDigits < 2 || r.MinDigits > 18) {
				return api.ErrInvalidInput
			}
		case api.PatternSuffix:
			s := strings.TrimSpace(r.Suffix)
			if len(s) == 0 || len(s) > maxSuffixDigits {
				return api.ErrInvalidInput
			}
			for i := 0; i < len(s); i++ {
				if s[i] < '0' || s[i] > '9' {
					return api.ErrInvalidInput
				}
			}
			if r.Enabled && len(s) == 1 {
				singleDigitMask |= 1 << (s[0] - '0')
			}
		case api.PatternMemorial:
			hasValid := r.Start >= 1
			for _, n := range r.Numbers {
				if n < 1 {
					return api.ErrInvalidInput
				}
				hasValid = true
			}
			if !hasValid {
				return api.ErrInvalidInput
			}
		}
	}
	// Reject rules that simultaneously block every trailing digit 0..9.
	if singleDigitMask == (1<<10)-1 {
		return api.ErrInvalidInput
	}
	return nil
}

func compileSnapshot(rules []api.SkipRule, vaultNumbers []int64) *Snapshot {
	snap := &Snapshot{}
	rawIntervals := make([]Interval, 0, len(rules)+len(vaultNumbers))
	for _, n := range vaultNumbers {
		if n >= 1 {
			rawIntervals = append(rawIntervals, Interval{Start: n, End: n})
		}
	}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		switch r.PatternType {
		case api.PatternRange:
			if r.Start >= 1 && r.End >= r.Start {
				rawIntervals = append(rawIntervals, Interval{Start: r.Start, End: r.End})
			}
		case api.PatternMemorial:
			if r.Start >= 1 {
				rawIntervals = append(rawIntervals, Interval{Start: r.Start, End: r.Start})
			}
			for _, n := range r.Numbers {
				if n >= 1 {
					rawIntervals = append(rawIntervals, Interval{Start: n, End: n})
				}
			}
		case api.PatternRepeating:
			minD := r.MinDigits
			if minD < 2 {
				minD = defaultRepeatingMinDigits
			}
			if !snap.checkRepeating || minD < snap.repeatingMinDigits {
				snap.checkRepeating = true
				snap.repeatingMinDigits = minD
			}
		case api.PatternSequential:
			minD := r.MinDigits
			if minD < 3 {
				minD = defaultSequentialMinDigits
			}
			if !snap.checkSequential || minD < snap.sequentialMinDigits {
				snap.checkSequential = true
				snap.sequentialMinDigits = minD
			}
		case api.PatternPalindrome:
			minD := r.MinDigits
			if minD < 2 {
				minD = defaultPalindromeMinDigits
			}
			if !snap.checkPalindrome || minD < snap.palindromeMinDigits {
				snap.checkPalindrome = true
				snap.palindromeMinDigits = minD
			}
		case api.PatternSuffix:
			if m, ok := compileSuffix(r.Suffix); ok {
				snap.suffixes = append(snap.suffixes, m)
			}
		}
	}
	snap.intervals = normalizeIntervals(rawIntervals)
	return snap
}

func compileSuffix(raw string) (suffixMatcher, bool) {
	s := strings.TrimSpace(raw)
	if len(s) == 0 || len(s) > maxSuffixDigits {
		return suffixMatcher{}, false
	}
	rem, err := strconv.ParseInt(s, 10, 64)
	if err != nil || rem < 0 {
		return suffixMatcher{}, false
	}
	mod := int64(1)
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return suffixMatcher{}, false
		}
		mod *= 10
	}
	minVal := rem
	if s[0] == '0' {
		// Suffix with leading zero(s) like "000" matches 1000, 2000, ... (at least mod).
		minVal = mod
	}
	return suffixMatcher{mod: mod, rem: rem, minVal: minVal}, true
}

func (s *Snapshot) nextEligible(candidate int64) int64 {
	cur := candidate
	for step := 0; step < maxJumpIterations; step++ {
		if jumped, ok := s.jumpInterval(cur); ok {
			cur = jumped
			continue
		}
		if s.matchesPattern(cur) {
			cur++
			continue
		}
		return cur
	}
	return cur
}

func (s *Snapshot) jumpInterval(candidate int64) (int64, bool) {
	intervals := s.intervals
	if len(intervals) == 0 {
		return candidate, false
	}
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
		return intervals[lo].End + 1, true
	}
	return candidate, false
}

func (s *Snapshot) matchesPattern(n int64) bool {
	if s.checkRepeating && isRepeatingDigits(n, s.repeatingMinDigits) {
		return true
	}
	if s.checkSequential && isSequentialDigits(n, s.sequentialMinDigits) {
		return true
	}
	if s.checkPalindrome && isPalindromeDigits(n, s.palindromeMinDigits) {
		return true
	}
	for _, m := range s.suffixes {
		if n >= m.minVal && n%m.mod == m.rem {
			return true
		}
	}
	return false
}

func isRepeatingDigits(n int64, minDigits int) bool {
	if n < 10 {
		return false
	}
	last := n % 10
	count := 0
	for x := n; x > 0; x /= 10 {
		if x%10 != last {
			return false
		}
		count++
	}
	return count >= minDigits
}

func isSequentialDigits(n int64, minDigits int) bool {
	var digits [20]byte
	length := 0
	for x := n; x > 0; x /= 10 {
		digits[length] = byte(x % 10)
		length++
	}
	if length < minDigits {
		return false
	}
	// digits[0] is least significant, digits[length-1] is most significant.
	asc := true
	desc := true
	for i := length - 1; i > 0; i-- {
		diff := int(digits[i-1]) - int(digits[i])
		if diff != 1 {
			asc = false
		}
		if diff != -1 {
			desc = false
		}
		if !asc && !desc {
			return false
		}
	}
	return asc || desc
}

func isPalindromeDigits(n int64, minDigits int) bool {
	var digits [20]byte
	length := 0
	for x := n; x > 0; x /= 10 {
		digits[length] = byte(x % 10)
		length++
	}
	if length < minDigits {
		return false
	}
	for i, j := 0, length-1; i < j; i, j = i+1, j-1 {
		if digits[i] != digits[j] {
			return false
		}
	}
	return true
}

func normalizeIntervals(raw []Interval) []Interval {
	if len(raw) == 0 {
		return nil
	}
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
