// Package api defines the vendor-neutral domain types and persistence port for
// community UGC machine translation caching and daily quota enforcement.
package api

import (
	"context"
	"time"
)

const (
	// PurgeScopeExpired deletes only expired cached translation entries.
	PurgeScopeExpired = "expired"
	// PurgeScopeAll deletes every cached translation entry.
	PurgeScopeAll = "all"
)

// CacheKey uniquely identifies a cached translation by normalized content digest and language pair.
type CacheKey struct {
	TextHash   string
	SourceLang string
	TargetLang string
}

// CacheEntry holds one cached translation record.
type CacheEntry struct {
	TextHash           string
	SourceLang         string
	TargetLang         string
	TranslatedText     string
	DetectedSourceLang string
	Provider           string
	Hits               int64
	CreatedAt          time.Time
	ExpiresAt          time.Time
}

// QuotaCheck describes one atomic daily quota reservation check.
type QuotaCheck struct {
	ActorKey  string
	DayKey    string
	Limit     int
	Now       time.Time
	ExpiresAt time.Time
}

// QuotaOutcome reports whether a daily translation quota check was admitted.
type QuotaOutcome struct {
	Allowed   bool
	Used      int
	Limit     int
	Remaining int
}

// CacheStats summarizes translation cache occupancy and hit counts.
type CacheStats struct {
	TotalEntries   int64
	ActiveEntries  int64
	ExpiredEntries int64
	TotalHits      int64
}

// PurgeOutcome reports the result of an admin cache purge.
type PurgeOutcome struct {
	Scope        string
	DeletedCount int64
}

// Store is the vendor-neutral storage port exposed as "translation.store@1".
type Store interface {
	GetCached(ctx context.Context, key CacheKey, now time.Time) (CacheEntry, bool, error)
	PutCached(ctx context.Context, entry CacheEntry) error
	ConsumeDailyQuota(ctx context.Context, req QuotaCheck) (QuotaOutcome, error)
	Stats(ctx context.Context, now time.Time) (CacheStats, error)
	Purge(ctx context.Context, scope string, now time.Time) (PurgeOutcome, error)
}
