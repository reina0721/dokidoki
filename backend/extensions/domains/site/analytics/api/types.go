// Package api declares the public vendor-neutral domain types and capability
// ports owned by domains.analytics.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const (
	CategoryActivity        = "activity"
	CategoryContentCreated  = "content_created"
	CategoryContentConsumed = "content_consumed"
	CategoryInteraction     = "interaction"
	CategoryModeration      = "moderation"
	CategoryRevenue         = "revenue"

	MetricActive          = "active"
	MetricNewUser         = "new_user"
	MetricView            = "view"
	MetricPlay            = "play"
	MetricRead            = "read"
	MetricBacklogSnapshot = "backlog_snapshot"
	MetricResolved        = "resolved"
	MetricSLABreached     = "sla_breached"
	MetricGrossCents      = "gross_cents"
	MetricCoinIssued      = "coin_issued"
	MetricCoinSpent       = "coin_spent"

	DayKeyLayout = "2006-01-02"
)

var (
	ErrUnavailable      = errors.New("analytics: storage backend unavailable")
	ErrDisabled         = errors.New("analytics: aggregation disabled by runtime config")
	ErrInvalidDateRange = errors.New("analytics: invalid date range")
	ErrRangeTooLarge    = errors.New("analytics: date range exceeds maximum")
	ErrInvalidEvent     = errors.New("analytics: invalid event")
)

// CollectorSpec is a structural unnamed struct alias accepted by passive slot
// "analytics.collectors@1". Any domain leaf can declare an identical local alias
// to contribute point-in-time live BI counters without importing domains.analytics.
type CollectorSpec = struct {
	Name    string
	Collect func(ctx context.Context, dayKey string) (map[string]int64, error)
}

// Event represents one near-real-time operational telemetry event stored in site-bi-events.
// ActorHash holds a domain-separated SHA-256 digest and never stores raw account identifiers.
type Event struct {
	DayKey          string
	Category        string
	Metric          string
	Dimension       string
	ActorHash       string
	IsNewUser       bool
	IsCreator       bool
	Value           int64
	DurationSeconds int64
	OccurredAt      time.Time
}

// ContentConsumedBreakdown splits daily consumption volume by surface mode.
type ContentConsumedBreakdown struct {
	Views int64
	Plays int64
	Reads int64
	Total int64
}

// DayEventAggregate summarizes raw site-bi-events records for a single UTC day.
type DayEventAggregate struct {
	ContentCreated          map[string]int64
	ContentCreatedTotal     int64
	ContentConsumed         ContentConsumedBreakdown
	Interactions            int64
	HasBacklogSnapshot      bool
	ModerationBacklog       int64
	ModerationResolved      int64
	ModerationTotalSLASecs  int64
	ModerationBreachedSLA   int64
	RevenueGrossCents       int64
	CoinIssued              int64
	CoinSpent               int64
	EventNewUsers           int64
}

// DailySnapshot is one persisted daily site-wide BI rollup keyed by unique UTC dayKey (YYYY-MM-DD).
type DailySnapshot struct {
	DayKey                  string
	DAU                     int64
	MAU                     int64
	NewUsers                int64
	ActiveCreators          int64
	ContentCreated          map[string]int64
	ContentCreatedTotal     int64
	ContentConsumed         ContentConsumedBreakdown
	Interactions            int64
	ModerationBacklog       int64
	ModerationResolved      int64
	ModerationAvgSLASeconds float64
	ModerationBreachedSLA   int64
	RevenueGrossCents       int64
	CoinIssued              int64
	CoinSpent               int64
	CollectorCounters       map[string]int64
	ComputedAt              time.Time
}

// CohortSnapshot is one persisted D1/D7/D30 retention snapshot keyed by unique cohortDay (YYYY-MM-DD).
type CohortSnapshot struct {
	CohortDay   string
	CohortSize  int64
	D1Retained  int64
	D7Retained  int64
	D30Retained int64
	D1Rate      float64
	D7Rate      float64
	D30Rate     float64
	ComputedAt  time.Time
}

// DailyRollupSummary captures the outputs of rolling up one UTC day.
type DailyRollupSummary struct {
	Daily   DailySnapshot
	Cohorts []CohortSnapshot
}

// RangeRollupSummary captures the outputs of rolling up a contiguous range of UTC days.
type RangeRollupSummary struct {
	FromDay        string
	ToDay          string
	DaysComputed   int
	CohortsUpdated int
	Daily          []DailySnapshot
	Cohorts        []CohortSnapshot
}

// Tracker is the narrow write capability ("analytics.tracker@1") consumed by domain leaves
// or telemetry bridges to emit site-wide operational events and anonymized actor activity.
type Tracker interface {
	RecordEvent(ctx context.Context, event Event) error
	RecordBatch(ctx context.Context, events []Event) (int, error)
	RecordActiveActor(ctx context.Context, dayKey, accountID string, isNewUser, isCreator bool) error
}

// Store is the complete persistence capability ("analytics.store@1") owned by domains.analytics.
type Store interface {
	Tracker
	AggregateDayEvents(ctx context.Context, dayKey string, slaTargetSeconds int64) (DayEventAggregate, error)
	CountActiveActors(ctx context.Context, fromDay, toDay string) (int64, error)
	CountActiveCreators(ctx context.Context, dayKey string) (int64, error)
	CountNewUsers(ctx context.Context, dayKey string) (int64, error)
	ComputeCohortRetention(ctx context.Context, cohortDay, d1Day, d7Day, d30Day string) (cohortSize, d1Retained, d7Retained, d30Retained int64, err error)
	SaveDailySnapshot(ctx context.Context, snap DailySnapshot) error
	ListDailySnapshots(ctx context.Context, fromDay, toDay string) ([]DailySnapshot, error)
	SaveCohortSnapshot(ctx context.Context, snap CohortSnapshot) error
	ListCohortSnapshots(ctx context.Context, fromDay, toDay string) ([]CohortSnapshot, error)
}

// Rollup is the computation capability ("analytics.rollup@1") exposed by domains.analytics.worker.
type Rollup interface {
	RollupDay(ctx context.Context, dayKey string) (DailyRollupSummary, error)
	RollupRange(ctx context.Context, fromDay, toDay string) (RangeRollupSummary, error)
}

// HashActor deterministically converts a raw account identifier into a domain-separated
// 64-char lowercase hex SHA-256 hash so raw PII is never stored in BI collections.
// Already-hashed 64-char lowercase hex values are returned unchanged.
func HashActor(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if IsHashedActor(trimmed) {
		return trimmed
	}
	sum := sha256.Sum256([]byte("site-bi-actor\x00" + trimmed))
	return hex.EncodeToString(sum[:])
}

// IsHashedActor reports whether s is a 64-character lowercase hexadecimal SHA-256 digest.
func IsHashedActor(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ValidCategory reports whether cat is a supported BI event category.
func ValidCategory(cat string) bool {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case CategoryActivity,
		CategoryContentCreated,
		CategoryContentConsumed,
		CategoryInteraction,
		CategoryModeration,
		CategoryRevenue:
		return true
	default:
		return false
	}
}

// ValidDayKey reports whether dayKey is a canonical UTC YYYY-MM-DD date string.
func ValidDayKey(dayKey string) bool {
	if len(dayKey) != len(DayKeyLayout) {
		return false
	}
	parsed, err := time.Parse(DayKeyLayout, dayKey)
	return err == nil && parsed.Format(DayKeyLayout) == dayKey
}
