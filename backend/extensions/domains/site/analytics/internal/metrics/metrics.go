// Package metrics provides pure, deterministic BI aggregation mathematics and
// UTC calendar-day range utilities for domains.analytics.
package metrics

import (
	"math"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

const (
	defaultRangeDays = 30
	rollingMAUDays   = 30
)

// DateRange represents an inclusive range of UTC calendar days [From, To].
type DateRange struct {
	From string
	To   string
	Days int
}

// PeriodDelta captures absolute and relative movement between current and previous periods.
type PeriodDelta struct {
	Current    int64
	Previous   int64
	Change     int64
	ChangeRate float64
}

// WeightedRetention holds cohort-size-weighted D1, D7, and D30 retention rates across a range.
type WeightedRetention struct {
	TotalCohortSize int64
	D1Rate          float64
	D7Rate          float64
	D30Rate         float64
}

// FormatDayKey converts t into a UTC YYYY-MM-DD day key.
func FormatDayKey(t time.Time) string {
	return t.UTC().Format(api.DayKeyLayout)
}

// ParseDayKey strictly parses a canonical YYYY-MM-DD date string into UTC midnight.
func ParseDayKey(dayKey string) (time.Time, error) {
	trimmed := strings.TrimSpace(dayKey)
	if len(trimmed) != len(api.DayKeyLayout) {
		return time.Time{}, api.ErrInvalidDateRange
	}
	t, err := time.Parse(api.DayKeyLayout, trimmed)
	if err != nil || t.Format(api.DayKeyLayout) != trimmed {
		return time.Time{}, api.ErrInvalidDateRange
	}
	return t.UTC(), nil
}

// ShiftDayKey adds deltaDays calendar days to a canonical YYYY-MM-DD day key.
func ShiftDayKey(dayKey string, deltaDays int) (string, error) {
	t, err := ParseDayKey(dayKey)
	if err != nil {
		return "", err
	}
	return FormatDayKey(t.AddDate(0, 0, deltaDays)), nil
}

// RollingMAUStart returns the inclusive start dayKey for the 30-day rolling MAU window ending on dayKey.
func RollingMAUStart(dayKey string) (string, error) {
	return ShiftDayKey(dayKey, -(rollingMAUDays - 1))
}

// ResolveDateRange validates optional from/to YYYY-MM-DD bounds, applying a default 30-day
// trailing window when omitted and enforcing from <= to and inclusive days <= maxRangeDays.
func ResolveDateRange(fromRaw, toRaw string, maxRangeDays int, now time.Time) (DateRange, error) {
	if maxRangeDays < 1 {
		maxRangeDays = defaultRangeDays
	}
	today := FormatDayKey(now)
	hasFrom := strings.TrimSpace(fromRaw) != ""
	hasTo := strings.TrimSpace(toRaw) != ""

	var (
		fromTime time.Time
		toTime   time.Time
		err      error
	)
	if hasFrom {
		fromTime, err = ParseDayKey(fromRaw)
		if err != nil {
			return DateRange{}, api.ErrInvalidDateRange
		}
	}
	if hasTo {
		toTime, err = ParseDayKey(toRaw)
		if err != nil {
			return DateRange{}, api.ErrInvalidDateRange
		}
	}

	defWindow := min(defaultRangeDays, maxRangeDays)
	switch {
	case !hasFrom && !hasTo:
		toTime, _ = ParseDayKey(today)
		fromTime = toTime.AddDate(0, 0, -(defWindow - 1))
	case hasFrom && !hasTo:
		toTime, _ = ParseDayKey(today)
	case !hasFrom && hasTo:
		fromTime = toTime.AddDate(0, 0, -(defWindow - 1))
	}

	if fromTime.After(toTime) {
		return DateRange{}, api.ErrInvalidDateRange
	}
	days := int(toTime.Sub(fromTime)/(24*time.Hour)) + 1
	if days > maxRangeDays {
		return DateRange{}, api.ErrRangeTooLarge
	}
	return DateRange{
		From: FormatDayKey(fromTime),
		To:   FormatDayKey(toTime),
		Days: days,
	}, nil
}

// EnumerateDays returns all canonical YYYY-MM-DD day keys in inclusive [fromDay, toDay].
func EnumerateDays(fromDay, toDay string) ([]string, error) {
	fromTime, err := ParseDayKey(fromDay)
	if err != nil {
		return nil, err
	}
	toTime, err := ParseDayKey(toDay)
	if err != nil {
		return nil, err
	}
	if fromTime.After(toTime) {
		return nil, api.ErrInvalidDateRange
	}
	days := int(toTime.Sub(fromTime)/(24*time.Hour)) + 1
	out := make([]string, 0, days)
	for cur := fromTime; !cur.After(toTime); cur = cur.AddDate(0, 0, 1) {
		out = append(out, FormatDayKey(cur))
	}
	return out, nil
}

// PreviousPeriod returns the immediately preceding equal-length UTC calendar range.
func PreviousPeriod(r DateRange) (DateRange, error) {
	fromTime, err := ParseDayKey(r.From)
	if err != nil {
		return DateRange{}, err
	}
	days := r.Days
	if days < 1 {
		days = 1
	}
	prevTo := fromTime.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))
	return DateRange{
		From: FormatDayKey(prevFrom),
		To:   FormatDayKey(prevTo),
		Days: days,
	}, nil
}

// Stickiness computes the DAU/MAU stickiness ratio clamped to [0, 1] and rounded to 4 decimals.
func Stickiness(dau, mau int64) float64 {
	if dau <= 0 || mau <= 0 {
		return 0
	}
	return round4(clamp01(float64(dau) / float64(mau)))
}

// RetentionRate computes retained / cohortSize clamped to [0, 1] and rounded to 4 decimals.
func RetentionRate(retained, cohortSize int64) float64 {
	if retained <= 0 || cohortSize <= 0 {
		return 0
	}
	return round4(clamp01(float64(retained) / float64(cohortSize)))
}

// WeightedCohortRetention computes cohort-size-weighted D1, D7, and D30 retention rates.
func WeightedCohortRetention(cohorts []api.CohortSnapshot) WeightedRetention {
	var totalSize, d1Sum, d7Sum, d30Sum int64
	for _, c := range cohorts {
		if c.CohortSize <= 0 {
			continue
		}
		totalSize += c.CohortSize
		d1Sum += c.D1Retained
		d7Sum += c.D7Retained
		d30Sum += c.D30Retained
	}
	if totalSize == 0 {
		return WeightedRetention{}
	}
	return WeightedRetention{
		TotalCohortSize: totalSize,
		D1Rate:          RetentionRate(d1Sum, totalSize),
		D7Rate:          RetentionRate(d7Sum, totalSize),
		D30Rate:         RetentionRate(d30Sum, totalSize),
	}
}

// AvgSLASeconds computes mean moderation resolution latency in seconds, rounded to 2 decimals.
func AvgSLASeconds(totalDurationSeconds, resolved int64) float64 {
	if totalDurationSeconds <= 0 || resolved <= 0 {
		return 0
	}
	return round2(float64(totalDurationSeconds) / float64(resolved))
}

// SLABreachRate computes breached / resolved clamped to [0, 1] and rounded to 4 decimals.
func SLABreachRate(breached, resolved int64) float64 {
	if breached <= 0 || resolved <= 0 {
		return 0
	}
	return round4(clamp01(float64(breached) / float64(resolved)))
}

// CoinVelocity computes the virtual economy spend-to-issue velocity ratio rounded to 4 decimals.
func CoinVelocity(spent, issued int64) float64 {
	if spent <= 0 || issued <= 0 {
		return 0
	}
	return round4(float64(spent) / float64(issued))
}

// Delta computes period-over-period change and relative change rate without NaN or Inf.
func Delta(current, previous int64) PeriodDelta {
	change := current - previous
	var rate float64
	switch {
	case previous == 0 && current == 0:
		rate = 0
	case previous == 0 && current > 0:
		rate = 1
	case previous == 0 && current < 0:
		rate = -1
	default:
		rate = round4(float64(change) / float64(math.Abs(float64(previous))))
	}
	return PeriodDelta{
		Current:    current,
		Previous:   previous,
		Change:     change,
		ChangeRate: rate,
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
