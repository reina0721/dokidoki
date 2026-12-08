package store

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
)

const (
	l1CacheMaxEntries = 2048
	l1CacheDefaultTTL = 15 * time.Minute
)

// TranslationStore implements api.Store backed by an optional L1 hotcache namespace
// and L2 datastore persistence in translation-cache and translation-daily-usage.
type TranslationStore struct {
	Store datastore.Store
	Clock clock.Source

	l1     hotcache.Namespace
	l1Hits atomic.Int64
}

// New constructs a TranslationStore, opening an optional bounded L1 hotcache namespace
// without performing I/O or spawning background goroutines.
func New(ds datastore.Store, cacheFactory hotcache.Factory, clk clock.Source) *TranslationStore {
	s := &TranslationStore{
		Store: ds,
		Clock: clk,
	}
	if cacheFactory != nil {
		if ns, err := cacheFactory.Namespace(hotcache.Spec{
			Name:       "translation-cache",
			MaxEntries: l1CacheMaxEntries,
			DefaultTTL: l1CacheDefaultTTL,
		}); err == nil {
			s.l1 = ns
		}
	}
	return s
}

func (s *TranslationStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("translation datastore unavailable")
	}
	return s.Store, nil
}

func (s *TranslationStore) effectiveNow(explicit time.Time) time.Time {
	if !explicit.IsZero() {
		return explicit.UTC()
	}
	return clock.Now(s.Clock).UTC()
}

func l1Key(k api.CacheKey) string {
	return k.TextHash + "\x00" + k.SourceLang + "\x00" + k.TargetLang
}

func l1TTL(expiresAt, now time.Time) time.Duration {
	remaining := expiresAt.Sub(now)
	if remaining <= 0 {
		return 0
	}
	if remaining > l1CacheDefaultTTL {
		return l1CacheDefaultTTL
	}
	return remaining
}

// GetCached checks the L1 hotcache first and falls back to datastore translation-cache.
func (s *TranslationStore) GetCached(ctx context.Context, key api.CacheKey, now time.Time) (api.CacheEntry, bool, error) {
	now = s.effectiveNow(now)
	ck := l1Key(key)

	if s.l1 != nil {
		if raw, ok := s.l1.Get(ctx, ck); ok {
			if entry, valid := raw.(api.CacheEntry); valid {
				if entry.ExpiresAt.After(now) {
					s.l1Hits.Add(1)
					return entry, true, nil
				}
				s.l1.Delete(ck)
			}
		}
	}

	ds, err := s.requireStore()
	if err != nil {
		return api.CacheEntry{}, false, err
	}
	col := ds.Collection(cacheCollection)
	filter := datastore.And(
		datastore.Eq("textHash", key.TextHash),
		datastore.Eq("sourceLang", key.SourceLang),
		datastore.Eq("targetLang", key.TargetLang),
		datastore.Gt("expiresAt", now),
	)
	mut := datastore.NewMutation().
		Inc("hits", int64(1)).
		Set("lastAccessedAt", now)

	var doc cacheDoc
	err = col.FindOneAndUpdate(ctx, filter, mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CacheEntry{}, false, nil
	}
	if err != nil {
		return api.CacheEntry{}, false, err
	}

	entry := doc.toAPI()
	if s.l1 != nil {
		if ttl := l1TTL(entry.ExpiresAt, now); ttl > 0 {
			s.l1.Set(ctx, ck, hotcache.Entry{Value: entry, TTL: ttl})
		}
	}
	return entry, true, nil
}

// PutCached upserts a translation cache entry into datastore and populates L1 hotcache.
func (s *TranslationStore) PutCached(ctx context.Context, entry api.CacheEntry) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	now := s.effectiveNow(entry.CreatedAt)
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	col := ds.Collection(cacheCollection)
	filter := datastore.And(
		datastore.Eq("textHash", entry.TextHash),
		datastore.Eq("sourceLang", entry.SourceLang),
		datastore.Eq("targetLang", entry.TargetLang),
	)
	mut := datastore.NewMutation().
		Set("translatedText", entry.TranslatedText).
		Set("detectedSourceLang", entry.DetectedSourceLang).
		Set("provider", entry.Provider).
		Set("expiresAt", entry.ExpiresAt.UTC()).
		Set("updatedAt", now).
		Set("lastAccessedAt", now).
		SetOnInsert("textHash", entry.TextHash).
		SetOnInsert("sourceLang", entry.SourceLang).
		SetOnInsert("targetLang", entry.TargetLang).
		SetOnInsert("createdAt", entry.CreatedAt.UTC()).
		SetOnInsert("hits", int64(0))

	if _, err := col.UpdateOne(ctx, filter, mut, true); err != nil {
		return err
	}

	if s.l1 != nil {
		if ttl := l1TTL(entry.ExpiresAt, now); ttl > 0 {
			s.l1.Set(ctx, l1Key(api.CacheKey{
				TextHash:   entry.TextHash,
				SourceLang: entry.SourceLang,
				TargetLang: entry.TargetLang,
			}), hotcache.Entry{Value: entry, TTL: ttl})
		}
	}
	return nil
}

// ConsumeDailyQuota atomically reserves one request unit from actorKey's daily allowance.
func (s *TranslationStore) ConsumeDailyQuota(ctx context.Context, req api.QuotaCheck) (api.QuotaOutcome, error) {
	if req.Limit <= 0 {
		return api.QuotaOutcome{Allowed: false, Used: 0, Limit: 0, Remaining: 0}, nil
	}
	ds, err := s.requireStore()
	if err != nil {
		return api.QuotaOutcome{}, err
	}
	now := s.effectiveNow(req.Now)
	expiresAt := req.ExpiresAt.UTC()
	if expiresAt.IsZero() {
		expiresAt = now.Add(48 * time.Hour)
	}
	col := ds.Collection(dailyUsageCollection)

	tryIncrement := func() (dailyUsageDoc, bool, error) {
		var doc dailyUsageDoc
		filter := datastore.And(
			datastore.Eq("actorKey", req.ActorKey),
			datastore.Eq("dayKey", req.DayKey),
			datastore.Lt("count", req.Limit),
		)
		mut := datastore.NewMutation().
			Inc("count", 1).
			Set("updatedAt", now).
			Set("expiresAt", expiresAt)
		err := col.FindOneAndUpdate(ctx, filter, mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return dailyUsageDoc{}, false, nil
		}
		if err != nil {
			return dailyUsageDoc{}, false, err
		}
		return doc, true, nil
	}

	if doc, ok, err := tryIncrement(); err != nil {
		return api.QuotaOutcome{}, err
	} else if ok {
		rem := req.Limit - doc.Count
		if rem < 0 {
			rem = 0
		}
		return api.QuotaOutcome{Allowed: true, Used: doc.Count, Limit: req.Limit, Remaining: rem}, nil
	}

	newDoc := dailyUsageDoc{
		ActorKey:  req.ActorKey,
		DayKey:    req.DayKey,
		Count:     1,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: expiresAt,
	}
	if err := col.InsertOne(ctx, newDoc); err == nil {
		return api.QuotaOutcome{Allowed: true, Used: 1, Limit: req.Limit, Remaining: req.Limit - 1}, nil
	} else if !errors.Is(err, datastore.ErrDuplicateKey) {
		return api.QuotaOutcome{}, err
	}

	// Concurrent first insert won; retry atomic bounded increment once.
	if doc, ok, err := tryIncrement(); err != nil {
		return api.QuotaOutcome{}, err
	} else if ok {
		rem := req.Limit - doc.Count
		if rem < 0 {
			rem = 0
		}
		return api.QuotaOutcome{Allowed: true, Used: doc.Count, Limit: req.Limit, Remaining: rem}, nil
	}

	used := req.Limit
	var existing dailyUsageDoc
	if err := col.FindOne(ctx, datastore.And(
		datastore.Eq("actorKey", req.ActorKey),
		datastore.Eq("dayKey", req.DayKey),
	), datastore.FindOneOptions{}, &existing); err == nil && existing.Count > 0 {
		used = existing.Count
	}
	return api.QuotaOutcome{Allowed: false, Used: used, Limit: req.Limit, Remaining: 0}, nil
}

// Stats returns translation cache entry counts and aggregate cache hits across L1 and L2.
func (s *TranslationStore) Stats(ctx context.Context, now time.Time) (api.CacheStats, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.CacheStats{}, err
	}
	now = s.effectiveNow(now)
	col := ds.Collection(cacheCollection)

	var rows []statsAggDoc
	if err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Metrics: []datastore.GroupMetric{
			{As: "totalEntries", Func: datastore.AggCount},
			{As: "totalHits", Func: datastore.AggSum, Field: "hits"},
		},
	}, &rows); err != nil {
		return api.CacheStats{}, err
	}

	activeEntries, err := col.Count(ctx, datastore.Gt("expiresAt", now))
	if err != nil {
		return api.CacheStats{}, err
	}

	out := api.CacheStats{
		TotalHits: s.l1Hits.Load(),
	}
	if len(rows) > 0 {
		out.TotalEntries = rows[0].TotalEntries
		out.ActiveEntries = activeEntries
		out.ExpiredEntries = max(int64(0), rows[0].TotalEntries-activeEntries)
		out.TotalHits += rows[0].TotalHits
	}
	return out, nil
}

// Purge deletes either expired or all cached translations from datastore and flushes L1 hotcache.
func (s *TranslationStore) Purge(ctx context.Context, scope string, now time.Time) (api.PurgeOutcome, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.PurgeOutcome{}, err
	}
	now = s.effectiveNow(now)
	col := ds.Collection(cacheCollection)

	effectiveScope := api.PurgeScopeExpired
	filter := datastore.Lte("expiresAt", now)
	if scope == api.PurgeScopeAll {
		effectiveScope = api.PurgeScopeAll
		filter = datastore.All()
	}

	deleted, err := col.DeleteMany(ctx, filter)
	if err != nil {
		return api.PurgeOutcome{}, err
	}
	if s.l1 != nil {
		s.l1.Purge()
	}
	if effectiveScope == api.PurgeScopeAll {
		s.l1Hits.Store(0)
	}
	return api.PurgeOutcome{
		Scope:        effectiveScope,
		DeletedCount: deleted,
	}, nil
}
