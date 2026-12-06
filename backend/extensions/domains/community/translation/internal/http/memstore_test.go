package httpapi_test

import (
	"context"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
)

type memStore struct {
	mu      sync.Mutex
	entries map[api.CacheKey]api.CacheEntry
	usage   map[string]int
	err     error
}

func newMemStore() *memStore {
	return &memStore{
		entries: map[api.CacheKey]api.CacheEntry{},
		usage:   map[string]int{},
	}
}

func (m *memStore) GetCached(_ context.Context, key api.CacheKey, now time.Time) (api.CacheEntry, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return api.CacheEntry{}, false, m.err
	}
	entry, ok := m.entries[key]
	if !ok || !entry.ExpiresAt.After(now) {
		return api.CacheEntry{}, false, nil
	}
	entry.Hits++
	m.entries[key] = entry
	return entry, true, nil
}

func (m *memStore) PutCached(_ context.Context, entry api.CacheEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	key := api.CacheKey{
		TextHash:   entry.TextHash,
		SourceLang: entry.SourceLang,
		TargetLang: entry.TargetLang,
	}
	m.entries[key] = entry
	return nil
}

func (m *memStore) ConsumeDailyQuota(_ context.Context, req api.QuotaCheck) (api.QuotaOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return api.QuotaOutcome{}, m.err
	}
	if req.Limit <= 0 {
		return api.QuotaOutcome{Allowed: false, Used: 0, Limit: 0, Remaining: 0}, nil
	}
	k := req.ActorKey + "|" + req.DayKey
	cur := m.usage[k]
	if cur >= req.Limit {
		return api.QuotaOutcome{Allowed: false, Used: cur, Limit: req.Limit, Remaining: 0}, nil
	}
	cur++
	m.usage[k] = cur
	return api.QuotaOutcome{Allowed: true, Used: cur, Limit: req.Limit, Remaining: req.Limit - cur}, nil
}

func (m *memStore) Stats(_ context.Context, now time.Time) (api.CacheStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return api.CacheStats{}, m.err
	}
	var out api.CacheStats
	for _, entry := range m.entries {
		out.TotalEntries++
		if entry.ExpiresAt.After(now) {
			out.ActiveEntries++
		} else {
			out.ExpiredEntries++
		}
		out.TotalHits += entry.Hits
	}
	return out, nil
}

func (m *memStore) Purge(_ context.Context, scope string, now time.Time) (api.PurgeOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return api.PurgeOutcome{}, m.err
	}
	var deleted int64
	for key, entry := range m.entries {
		if scope == api.PurgeScopeAll || !entry.ExpiresAt.After(now) {
			delete(m.entries, key)
			deleted++
		}
	}
	return api.PurgeOutcome{Scope: scope, DeletedCount: deleted}, nil
}
