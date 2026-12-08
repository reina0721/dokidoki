// Package ledger provides pure deterministic integer-cent pool allocation,
// period-key validation, and UTC calendar helpers for domains.monetization.
package ledger

import (
	"math"
	"math/big"
	"slices"
	"strings"
	"time"
)

const (
	monthKeyLayout = "2006-01"
	dayKeyLayout   = "2006-01-02"
	scoreScale     = 1_000_000.0
)

// ScoreCandidate represents one eligible work competing for a share of a fixed incentive pool.
type ScoreCandidate struct {
	WorkKind      string
	WorkID        string
	AdjustedScore float64
}

// PoolAllocation is one exact integer-cent allocation produced by AllocatePoolByScore.
type PoolAllocation struct {
	WorkKind      string
	WorkID        string
	AdjustedScore float64
	AmountCents   int64
}

// AllocatePoolByScore distributes poolCents proportionally across eligible candidates
// using exact big-integer largest-remainder math so sum(allocations) == poolCents with
// zero cent loss and zero overflow. Ties break by higher scaled score, then WorkKind, then WorkID.
func AllocatePoolByScore(poolCents int64, candidates []ScoreCandidate) []PoolAllocation {
	if poolCents <= 0 || len(candidates) == 0 {
		return nil
	}
	type part struct {
		workKind string
		workID   string
		score    float64
		weight   int64
		base     int64
		rem      *big.Int
	}
	parts := make([]part, 0, len(candidates))
	totalWeight := big.NewInt(0)
	for _, c := range candidates {
		if c.AdjustedScore <= 0 || math.IsNaN(c.AdjustedScore) || math.IsInf(c.AdjustedScore, 0) {
			continue
		}
		scaled := int64(math.Round(c.AdjustedScore * scoreScale))
		if scaled <= 0 {
			scaled = 1
		}
		totalWeight.Add(totalWeight, big.NewInt(scaled))
		parts = append(parts, part{
			workKind: c.WorkKind,
			workID:   c.WorkID,
			score:    c.AdjustedScore,
			weight:   scaled,
		})
	}
	if len(parts) == 0 || totalWeight.Sign() <= 0 {
		return nil
	}

	poolBig := big.NewInt(poolCents)
	var distributed int64
	for i := range parts {
		num := new(big.Int).Mul(poolBig, big.NewInt(parts[i].weight))
		quot, rem := new(big.Int).QuoRem(num, totalWeight, new(big.Int))
		base := quot.Int64()
		parts[i].base = base
		parts[i].rem = rem
		distributed += base
	}

	leftover := poolCents - distributed
	if leftover > 0 {
		order := make([]int, len(parts))
		for i := range order {
			order[i] = i
		}
		slices.SortFunc(order, func(a, b int) int {
			pa, pb := parts[a], parts[b]
			if cmp := pa.rem.Cmp(pb.rem); cmp != 0 {
				return -cmp // descending remainder
			}
			if pa.weight != pb.weight {
				if pa.weight > pb.weight {
					return -1
				}
				return 1
			}
			if cmp := strings.Compare(pa.workKind, pb.workKind); cmp != 0 {
				return cmp
			}
			return strings.Compare(pa.workID, pb.workID)
		})
		for i := int64(0); i < leftover; i++ {
			parts[order[i]].base++
		}
	}

	out := make([]PoolAllocation, len(parts))
	for i, p := range parts {
		out[i] = PoolAllocation{
			WorkKind:      p.workKind,
			WorkID:        p.workID,
			AdjustedScore: p.score,
			AmountCents:   p.base,
		}
	}
	return out
}

// MonthKeyFromMillis returns the canonical UTC YYYY-MM key for unix milliseconds.
func MonthKeyFromMillis(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(monthKeyLayout)
}

// PreviousMonthKey returns the canonical UTC YYYY-MM key for the month preceding nowMs.
func PreviousMonthKey(nowMs int64) string {
	t := time.UnixMilli(nowMs).UTC()
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, -1, 0).Format(monthKeyLayout)
}

// ValidMonthKey reports whether raw is a strict YYYY-MM period key.
func ValidMonthKey(raw string) bool {
	if len(raw) != len(monthKeyLayout) {
		return false
	}
	parsed, err := time.Parse(monthKeyLayout, raw)
	return err == nil && parsed.Format(monthKeyLayout) == raw
}

// MonthWindowMillis returns [startMs, endMs) UTC bounds for a canonical YYYY-MM period key.
func MonthWindowMillis(monthKey string) (int64, int64, bool) {
	if !ValidMonthKey(monthKey) {
		return 0, 0, false
	}
	start, err := time.Parse(monthKeyLayout, monthKey)
	if err != nil {
		return 0, 0, false
	}
	start = start.UTC()
	end := start.AddDate(0, 1, 0)
	return start.UnixMilli(), end.UnixMilli(), true
}

// DayWindowMillis returns [startMs, endMs) UTC bounds for a canonical YYYY-MM-DD day key.
func DayWindowMillis(dayKey string) (int64, int64, bool) {
	if len(dayKey) != len(dayKeyLayout) {
		return 0, 0, false
	}
	start, err := time.Parse(dayKeyLayout, dayKey)
	if err != nil || start.Format(dayKeyLayout) != dayKey {
		return 0, 0, false
	}
	start = start.UTC()
	return start.UnixMilli(), start.AddDate(0, 0, 1).UnixMilli(), true
}

// ClampFraudFactor constrains a riskcontrol fraud factor strictly to [0.0, 1.0].
func ClampFraudFactor(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 1.0
	}
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}
