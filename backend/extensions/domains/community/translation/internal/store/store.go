package store

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	l1CacheMaxEntries = 2048
	l1CacheDefaultTTL = 15 * time.Minute
)

// TranslationStore implements api.Store backed by an optional L1 hotcache namespace
// and L2 MongoDB persistence in translation-cache and translation-daily-usage.
type TranslationStore struct {
	DB    docconn.Connection
	Clock clock.Source

	l1     hotcache.Namespace
	l1Hits atomic.Int64
}

// New constructs a TranslationStore, opening an optional bounded L1 hotcache namespace
// without performing I/O or spawning background goroutines.
func New(db docconn.Connection, cacheFactory hotcache.Factory, clk clock.Source) *TranslationStore {
	s := &TranslationStore{
		DB:    db,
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

func (s *TranslationStore) database() (*mongo.Database, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("translation database unavailable")
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("translation database unavailable")
	}
	return db, nil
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

// GetCached checks the L1 hotcache first and falls back to MongoDB translation-cache.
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

	db, err := s.database()
	if err != nil {
		return api.CacheEntry{}, false, err
	}
	col := db.Collection(cacheCollection)
	filter := bson.D{
		{Key: "textHash", Value: key.TextHash},
		{Key: "sourceLang", Value: key.SourceLang},
		{Key: "targetLang", Value: key.TargetLang},
		{Key: "expiresAt", Value: bson.D{{Key: "$gt", Value: now}}},
	}
	update := bson.D{
		{Key: "$inc", Value: bson.D{{Key: "hits", Value: int64(1)}}},
		{Key: "$set", Value: bson.D{{Key: "lastAccessedAt", Value: now}}},
	}
	var doc cacheDoc
	err = col.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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

// PutCached upserts a translation cache entry into MongoDB and populates L1 hotcache.
func (s *TranslationStore) PutCached(ctx context.Context, entry api.CacheEntry) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	now := s.effectiveNow(entry.CreatedAt)
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	col := db.Collection(cacheCollection)
	filter := bson.D{
		{Key: "textHash", Value: entry.TextHash},
		{Key: "sourceLang", Value: entry.SourceLang},
		{Key: "targetLang", Value: entry.TargetLang},
	}
	update := bson.D{
		{Key: "$set", Value: bson.D{
			{Key: "translatedText", Value: entry.TranslatedText},
			{Key: "detectedSourceLang", Value: entry.DetectedSourceLang},
			{Key: "provider", Value: entry.Provider},
			{Key: "expiresAt", Value: entry.ExpiresAt.UTC()},
			{Key: "updatedAt", Value: now},
			{Key: "lastAccessedAt", Value: now},
		}},
		{Key: "$setOnInsert", Value: bson.D{
			{Key: "textHash", Value: entry.TextHash},
			{Key: "sourceLang", Value: entry.SourceLang},
			{Key: "targetLang", Value: entry.TargetLang},
			{Key: "createdAt", Value: entry.CreatedAt.UTC()},
			{Key: "hits", Value: int64(0)},
		}},
	}
	if _, err := col.UpdateOne(ctx, filter, update, options.UpdateOne().SetUpsert(true)); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.QuotaOutcome{}, err
	}
	now := s.effectiveNow(req.Now)
	expiresAt := req.ExpiresAt.UTC()
	if expiresAt.IsZero() {
		expiresAt = now.Add(48 * time.Hour)
	}
	col := db.Collection(dailyUsageCollection)

	tryIncrement := func() (dailyUsageDoc, bool, error) {
		var doc dailyUsageDoc
		filter := bson.D{
			{Key: "actorKey", Value: req.ActorKey},
			{Key: "dayKey", Value: req.DayKey},
			{Key: "count", Value: bson.D{{Key: "$lt", Value: req.Limit}}},
		}
		update := bson.D{
			{Key: "$inc", Value: bson.D{{Key: "count", Value: 1}}},
			{Key: "$set", Value: bson.D{
				{Key: "updatedAt", Value: now},
				{Key: "expiresAt", Value: expiresAt},
			}},
		}
		err := col.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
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
	if _, err := col.InsertOne(ctx, newDoc); err == nil {
		return api.QuotaOutcome{Allowed: true, Used: 1, Limit: req.Limit, Remaining: req.Limit - 1}, nil
	} else if !mongo.IsDuplicateKeyError(err) {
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
	if err := col.FindOne(ctx, bson.D{
		{Key: "actorKey", Value: req.ActorKey},
		{Key: "dayKey", Value: req.DayKey},
	}).Decode(&existing); err == nil && existing.Count > 0 {
		used = existing.Count
	}
	return api.QuotaOutcome{Allowed: false, Used: used, Limit: req.Limit, Remaining: 0}, nil
}

// Stats returns translation cache entry counts and aggregate cache hits across L1 and L2.
func (s *TranslationStore) Stats(ctx context.Context, now time.Time) (api.CacheStats, error) {
	db, err := s.database()
	if err != nil {
		return api.CacheStats{}, err
	}
	now = s.effectiveNow(now)
	col := db.Collection(cacheCollection)

	pipeline := mongo.Pipeline{
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: nil},
			{Key: "totalEntries", Value: bson.D{{Key: "$sum", Value: int64(1)}}},
			{Key: "activeEntries", Value: bson.D{{Key: "$sum", Value: bson.D{
				{Key: "$cond", Value: bson.A{
					bson.D{{Key: "$gt", Value: bson.A{"$expiresAt", now}}},
					int64(1),
					int64(0),
				}},
			}}}},
			{Key: "totalHits", Value: bson.D{{Key: "$sum", Value: "$hits"}}},
		}}},
	}
	cur, err := col.Aggregate(ctx, pipeline)
	if err != nil {
		return api.CacheStats{}, err
	}
	var rows []statsAggDoc
	decodeErr := cur.All(ctx, &rows)
	closeErr := cur.Close(ctx)
	if decodeErr != nil {
		return api.CacheStats{}, decodeErr
	}
	if closeErr != nil {
		return api.CacheStats{}, closeErr
	}

	out := api.CacheStats{
		TotalHits: s.l1Hits.Load(),
	}
	if len(rows) > 0 {
		out.TotalEntries = rows[0].TotalEntries
		out.ActiveEntries = rows[0].ActiveEntries
		out.ExpiredEntries = max(int64(0), rows[0].TotalEntries-rows[0].ActiveEntries)
		out.TotalHits += rows[0].TotalHits
	}
	return out, nil
}

// Purge deletes either expired or all cached translations from MongoDB and flushes L1 hotcache.
func (s *TranslationStore) Purge(ctx context.Context, scope string, now time.Time) (api.PurgeOutcome, error) {
	db, err := s.database()
	if err != nil {
		return api.PurgeOutcome{}, err
	}
	now = s.effectiveNow(now)
	col := db.Collection(cacheCollection)

	effectiveScope := api.PurgeScopeExpired
	filter := bson.D{{Key: "expiresAt", Value: bson.D{{Key: "$lte", Value: now}}}}
	if scope == api.PurgeScopeAll {
		effectiveScope = api.PurgeScopeAll
		filter = bson.D{}
	}

	res, err := col.DeleteMany(ctx, filter)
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
		DeletedCount: res.DeletedCount,
	}, nil
}
