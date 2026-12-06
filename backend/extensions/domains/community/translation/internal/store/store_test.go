package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/store"
)

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type fakeNamespace struct {
	mu      sync.Mutex
	entries map[string]hotcache.Entry
	purged  int
}

func (f *fakeNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if v, ok := f.Get(ctx, key); ok {
		return v, nil
	}
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	f.Set(ctx, key, e)
	return e.Value, nil
}

func (f *fakeNamespace) Get(_ context.Context, key string) (any, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.entries[key]
	if !ok {
		return nil, false
	}
	return e.Value, true
}

func (f *fakeNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries[key] = entry
}

func (f *fakeNamespace) Delete(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.entries, key)
}

func (f *fakeNamespace) Purge() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = map[string]hotcache.Entry{}
	f.purged++
}

type fakeFactory struct{ ns *fakeNamespace }

func (f fakeFactory) Namespace(_ hotcache.Spec) (hotcache.Namespace, error) { return f.ns, nil }

func TestL1HitBypassesDatabaseAndRespectsExpiry(t *testing.T) {
	ns := &fakeNamespace{entries: map[string]hotcache.Entry{}}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	st := store.New(nil, fakeFactory{ns: ns}, fakeClock{now: now})

	key := api.CacheKey{TextHash: "abc123", SourceLang: "en", TargetLang: "ja"}
	entry := api.CacheEntry{
		TextHash:           key.TextHash,
		SourceLang:         key.SourceLang,
		TargetLang:         key.TargetLang,
		TranslatedText:     "こんにちは",
		DetectedSourceLang: "en",
		Provider:           "sandbox",
		CreatedAt:          now,
		ExpiresAt:          now.Add(10 * time.Minute),
	}
	ns.Set(t.Context(), key.TextHash+"\x00"+key.SourceLang+"\x00"+key.TargetLang, hotcache.Entry{Value: entry, TTL: 10 * time.Minute})

	got, ok, err := st.GetCached(t.Context(), key, now.Add(time.Minute))
	if err != nil || !ok || got.TranslatedText != "こんにちは" {
		t.Fatalf("expected L1 hit without DB, got entry=%+v ok=%v err=%v", got, ok, err)
	}

	// Expired L1 entry is evicted and falls through to DB (nil DB returns error).
	if _, _, err := st.GetCached(t.Context(), key, now.Add(20*time.Minute)); err == nil {
		t.Fatal("expected expired L1 entry to fall through to unavailable database")
	}
	if _, stillPresent := ns.Get(t.Context(), key.TextHash+"\x00"+key.SourceLang+"\x00"+key.TargetLang); stillPresent {
		t.Fatal("expected expired L1 entry to be deleted from L1 namespace")
	}
}

func TestZeroQuotaRejectedWithoutDatabase(t *testing.T) {
	st := store.New(nil, nil, nil)
	out, err := st.ConsumeDailyQuota(t.Context(), api.QuotaCheck{
		ActorKey: "guest:abc",
		DayKey:   "2026-12-07",
		Limit:    0,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Allowed || out.Limit != 0 || out.Remaining != 0 {
		t.Fatalf("unexpected quota outcome: %+v", out)
	}
}

func TestPreparationMetadata(t *testing.T) {
	prep := store.Preparation()
	if prep.ID != "translation" || prep.Ensure == nil {
		t.Fatalf("unexpected preparation: %+v", prep)
	}
}
