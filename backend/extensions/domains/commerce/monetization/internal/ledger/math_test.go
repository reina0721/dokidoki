package ledger

import (
	"math"
	"testing"
	"time"
)

func TestAllocatePoolByScoreConservesExactCentsAndBreaksTiesDeterministically(t *testing.T) {
	// 100 cents across 3 equal works -> 34 + 33 + 33 = 100, tie broken by WorkKind/WorkID ascending.
	allocs := AllocatePoolByScore(100, []ScoreCandidate{
		{WorkKind: "video", WorkID: "v-3", AdjustedScore: 100.0},
		{WorkKind: "video", WorkID: "v-1", AdjustedScore: 100.0},
		{WorkKind: "video", WorkID: "v-2", AdjustedScore: 100.0},
	})
	if len(allocs) != 3 {
		t.Fatalf("expected 3 allocations, got %d", len(allocs))
	}
	var sum int64
	byID := map[string]int64{}
	for _, a := range allocs {
		sum += a.AmountCents
		byID[a.WorkID] = a.AmountCents
	}
	if sum != 100 {
		t.Fatalf("cent conservation violated: sum=%d want=100", sum)
	}
	if byID["v-1"] != 34 || byID["v-2"] != 33 || byID["v-3"] != 33 {
		t.Fatalf("unexpected deterministic tie-breaking: %+v", byID)
	}

	// Large pool with unequal fractional scores still conserves exact cents with zero overflow.
	largePool := int64(999_999_999_997)
	largeAllocs := AllocatePoolByScore(largePool, []ScoreCandidate{
		{WorkKind: "video", WorkID: "a", AdjustedScore: 1234.567},
		{WorkKind: "article", WorkID: "b", AdjustedScore: 8910.1112},
		{WorkKind: "moment", WorkID: "c", AdjustedScore: 0.001},
		{WorkKind: "video", WorkID: "bad-zero", AdjustedScore: 0},
		{WorkKind: "video", WorkID: "bad-nan", AdjustedScore: math.NaN()},
	})
	if len(largeAllocs) != 3 {
		t.Fatalf("expected 3 eligible allocations, got %d", len(largeAllocs))
	}
	var largeSum int64
	for _, a := range largeAllocs {
		largeSum += a.AmountCents
	}
	if largeSum != largePool {
		t.Fatalf("large pool conservation failed: sum=%d want=%d", largeSum, largePool)
	}
}

func TestPeriodKeyAndCalendarHelpers(t *testing.T) {
	jan := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC).UnixMilli()
	if got := MonthKeyFromMillis(jan); got != "2026-01" {
		t.Fatalf("MonthKeyFromMillis = %q, want 2026-01", got)
	}
	if got := PreviousMonthKey(jan); got != "2025-12" {
		t.Fatalf("PreviousMonthKey across year boundary = %q, want 2025-12", got)
	}
	if !ValidMonthKey("2026-12") || ValidMonthKey("2026-13") || ValidMonthKey("2026-1") {
		t.Fatal("ValidMonthKey validation mismatch")
	}
	start, end, ok := MonthWindowMillis("2026-02")
	if !ok || end-start != 28*24*int64(time.Hour/time.Millisecond) {
		t.Fatalf("unexpected Feb 2026 window: start=%d end=%d ok=%v", start, end, ok)
	}
	dStart, dEnd, ok := DayWindowMillis("2026-12-08")
	if !ok || dEnd-dStart != 24*int64(time.Hour/time.Millisecond) {
		t.Fatalf("unexpected day window: start=%d end=%d ok=%v", dStart, dEnd, ok)
	}
	if ClampFraudFactor(-0.5) != 0 || ClampFraudFactor(2.0) != 1 || ClampFraudFactor(0.4) != 0.4 || ClampFraudFactor(math.NaN()) != 1.0 {
		t.Fatal("ClampFraudFactor mismatch")
	}
}
