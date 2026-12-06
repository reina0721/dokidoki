package metrics

import (
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

func TestStickinessAndCohortRetentionMath(t *testing.T) {
	if got := Stickiness(0, 0); got != 0 {
		t.Fatalf("Stickiness(0,0) = %v, want 0", got)
	}
	if got := Stickiness(250, 1000); got != 0.25 {
		t.Fatalf("Stickiness(250,1000) = %v, want 0.25", got)
	}
	if got := Stickiness(1200, 1000); got != 1 {
		t.Fatalf("Stickiness(1200,1000) should clamp to 1, got %v", got)
	}

	if got := RetentionRate(33, 100); got != 0.33 {
		t.Fatalf("RetentionRate(33,100) = %v, want 0.33", got)
	}
	if got := RetentionRate(5, 0); got != 0 {
		t.Fatalf("RetentionRate(5,0) = %v, want 0", got)
	}

	// Weighted cohort retention: Cohort A (100 users: 50 D1, 30 D7, 10 D30) + Cohort B (300 users: 90 D1, 60 D7, 30 D30)
	// Total = 400; D1 = 140/400 = 0.35; D7 = 90/400 = 0.225; D30 = 40/400 = 0.10.
	w := WeightedCohortRetention([]api.CohortSnapshot{
		{CohortDay: "2026-11-01", CohortSize: 100, D1Retained: 50, D7Retained: 30, D30Retained: 10},
		{CohortDay: "2026-11-02", CohortSize: 300, D1Retained: 90, D7Retained: 60, D30Retained: 30},
		{CohortDay: "2026-11-03", CohortSize: 0, D1Retained: 0, D7Retained: 0, D30Retained: 0},
	})
	if w.TotalCohortSize != 400 || w.D1Rate != 0.35 || w.D7Rate != 0.225 || w.D30Rate != 0.1 {
		t.Fatalf("unexpected weighted retention: %+v", w)
	}
}

func TestSLABreachRateVelocityAndDeltas(t *testing.T) {
	if got := AvgSLASeconds(4500, 4); got != 1125 {
		t.Fatalf("AvgSLASeconds(4500,4) = %v, want 1125", got)
	}
	if got := AvgSLASeconds(100, 0); got != 0 {
		t.Fatalf("AvgSLASeconds(100,0) = %v, want 0", got)
	}
	if got := SLABreachRate(15, 200); got != 0.075 {
		t.Fatalf("SLABreachRate(15,200) = %v, want 0.075", got)
	}
	if got := SLABreachRate(10, 0); got != 0 {
		t.Fatalf("SLABreachRate(10,0) = %v, want 0", got)
	}
	if got := CoinVelocity(750, 1000); got != 0.75 {
		t.Fatalf("CoinVelocity(750,1000) = %v, want 0.75", got)
	}
	if got := CoinVelocity(100, 0); got != 0 {
		t.Fatalf("CoinVelocity(100,0) = %v, want 0", got)
	}

	d := Delta(150, 100)
	if d.Change != 50 || d.ChangeRate != 0.5 {
		t.Fatalf("unexpected delta(150,100): %+v", d)
	}
	dZero := Delta(42, 0)
	if dZero.Change != 42 || dZero.ChangeRate != 1 {
		t.Fatalf("unexpected delta(42,0): %+v", dZero)
	}
}

func TestResolveDateRangeAndPreviousPeriod(t *testing.T) {
	now := time.Date(2026, 12, 6, 14, 0, 0, 0, time.UTC)

	def, err := ResolveDateRange("", "", 180, now)
	if err != nil {
		t.Fatalf("default range failed: %v", err)
	}
	if def.From != "2026-11-07" || def.To != "2026-12-06" || def.Days != 30 {
		t.Fatalf("unexpected default range: %+v", def)
	}

	prev, err := PreviousPeriod(def)
	if err != nil {
		t.Fatalf("PreviousPeriod failed: %v", err)
	}
	if prev.From != "2026-10-08" || prev.To != "2026-11-06" || prev.Days != 30 {
		t.Fatalf("unexpected previous period: %+v", prev)
	}

	if _, err := ResolveDateRange("2026-12-10", "2026-12-06", 180, now); !errors.Is(err, api.ErrInvalidDateRange) {
		t.Fatalf("expected ErrInvalidDateRange for from > to, got %v", err)
	}
	if _, err := ResolveDateRange("2026-13-40", "2026-12-06", 180, now); !errors.Is(err, api.ErrInvalidDateRange) {
		t.Fatalf("expected ErrInvalidDateRange for invalid calendar date, got %v", err)
	}
	if _, err := ResolveDateRange("2026-01-01", "2026-12-06", 180, now); !errors.Is(err, api.ErrRangeTooLarge) {
		t.Fatalf("expected ErrRangeTooLarge, got %v", err)
	}

	days, err := EnumerateDays("2026-12-04", "2026-12-06")
	if err != nil || len(days) != 3 || days[0] != "2026-12-04" || days[2] != "2026-12-06" {
		t.Fatalf("unexpected enumerated days: %v err=%v", days, err)
	}
	mauStart, err := RollingMAUStart("2026-12-06")
	if err != nil || mauStart != "2026-11-07" {
		t.Fatalf("unexpected RollingMAUStart: %q err=%v", mauStart, err)
	}
}
