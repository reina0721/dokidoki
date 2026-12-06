package store

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

type spyCacheNamespace struct {
	mu      sync.Mutex
	entries map[string]any
	loads   atomic.Int64
	deletes atomic.Int64
}

func (s *spyCacheNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	s.mu.Lock()
	if v, ok := s.entries[key]; ok {
		s.mu.Unlock()
		return v, nil
	}
	s.mu.Unlock()
	s.loads.Add(1)
	entry, err := load(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.entries[key] = entry.Value
	s.mu.Unlock()
	return entry.Value, nil
}

func (s *spyCacheNamespace) Get(_ context.Context, key string) (any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.entries[key]
	return v, ok
}

func (s *spyCacheNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[key] = entry.Value
}

func (s *spyCacheNamespace) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
	s.deletes.Add(1)
}

func (s *spyCacheNamespace) Purge() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.entries)
}

type spyCacheFactory struct {
	ns   *spyCacheNamespace
	spec hotcache.Spec
}

func (f *spyCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.spec = spec
	return f.ns, nil
}

func TestComplianceStoreMongoIndexesCacheAndCleanup(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()

	if err := Preparation().Ensure(ctx, conn); err != nil {
		t.Fatalf("Preparation.Ensure: %v", err)
	}

	cacheNS := &spyCacheNamespace{entries: map[string]any{}}
	factory := &spyCacheFactory{ns: cacheNS}
	st, err := New(conn, factory)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	if factory.spec.Name != "compliance-policy" || factory.spec.DefaultTTL != 15*time.Second {
		t.Fatalf("unexpected cache spec: %+v", factory.spec)
	}

	now := time.Now().UnixMilli()
	rec := api.RealnameVerification{
		AccountID:      "acc-mongo-1",
		DocumentHash:   "doc-hash-unique-1",
		MaskedName:     "Z*",
		MaskedDocument: "110***********001X",
		DocumentType:   "national_id",
		BirthYearMonth: "1995-04",
		IsAdult:        true,
		ProviderRef:    "sandbox:1",
		VerifiedAt:     now,
	}
	if err := st.SaveRealnameVerification(ctx, rec); err != nil {
		t.Fatalf("SaveRealnameVerification: %v", err)
	}
	// Unique index on accountId
	if err := st.SaveRealnameVerification(ctx, api.RealnameVerification{
		AccountID:    "acc-mongo-1",
		DocumentHash: "doc-hash-other",
		VerifiedAt:   now,
	}); !errors.Is(err, api.ErrAlreadyVerified) {
		t.Fatalf("expected ErrAlreadyVerified, got %v", err)
	}
	// Unique index on documentHash
	if err := st.SaveRealnameVerification(ctx, api.RealnameVerification{
		AccountID:    "acc-mongo-2",
		DocumentHash: "doc-hash-unique-1",
		VerifiedAt:   now,
	}); !errors.Is(err, api.ErrDocumentAlreadyUsed) {
		t.Fatalf("expected ErrDocumentAlreadyUsed, got %v", err)
	}

	// Cache hit avoids second DB load
	snap1, err := st.GetPolicySnapshot(ctx, "acc-mongo-1")
	if err != nil || snap1.Verification == nil || !snap1.Verification.IsAdult {
		t.Fatalf("GetPolicySnapshot 1: %+v err=%v", snap1, err)
	}
	if _, err := st.GetPolicySnapshot(ctx, "acc-mongo-1"); err != nil {
		t.Fatalf("GetPolicySnapshot 2: %v", err)
	}
	if cacheNS.loads.Load() != 1 {
		t.Fatalf("expected 1 cache load before invalidation, got %d", cacheNS.loads.Load())
	}

	// UpsertYouthMode invalidates cache
	if err := st.UpsertYouthMode(ctx, api.YouthModeRecord{
		AccountID:         "acc-mongo-1",
		Enabled:           true,
		PinHash:           "$argon2id$v=19$m=32768,t=3,p=2$c2FsdA$aGFzaA",
		CurfewStartHour:   22,
		CurfewEndHour:     6,
		DailyLimitMinutes: 40,
		Timezone:          "Asia/Shanghai",
		UpdatedAt:         now,
	}); err != nil {
		t.Fatalf("UpsertYouthMode: %v", err)
	}
	active, err := st.IsYouthModeActive(ctx, "acc-mongo-1")
	if err != nil || !active {
		t.Fatalf("IsYouthModeActive = %v err=%v", active, err)
	}
	if cacheNS.loads.Load() != 2 {
		t.Fatalf("expected cache reload after UpsertYouthMode, got %d", cacheNS.loads.Load())
	}

	// Atomic heartbeat increment + day rollover
	ym, ok, err := st.RecordYouthUsage(ctx, "acc-mongo-1", "2026-06-15", 120, now+1000)
	if err != nil || !ok || ym.UsedSecondsToday != 120 || ym.UsageDay != "2026-06-15" {
		t.Fatalf("RecordYouthUsage 1: %+v ok=%v err=%v", ym, ok, err)
	}
	ym, ok, err = st.RecordYouthUsage(ctx, "acc-mongo-1", "2026-06-15", 180, now+2000)
	if err != nil || !ok || ym.UsedSecondsToday != 300 {
		t.Fatalf("RecordYouthUsage 2: %+v ok=%v err=%v", ym, ok, err)
	}
	ym, ok, err = st.RecordYouthUsage(ctx, "acc-mongo-1", "2026-06-16", 45, now+86400000)
	if err != nil || !ok || ym.UsedSecondsToday != 45 || ym.UsageDay != "2026-06-16" {
		t.Fatalf("RecordYouthUsage rollover: %+v ok=%v err=%v", ym, ok, err)
	}

	// Extension
	ext := now + 30*60*1000
	ym, ok, err = st.SetYouthExtension(ctx, "acc-mongo-1", ext, now+3000)
	if err != nil || !ok || ym.ExtendedUntil == nil || *ym.ExtendedUntil != ext {
		t.Fatalf("SetYouthExtension: %+v ok=%v err=%v", ym, ok, err)
	}

	// Cleanup removes both records and invalidates cache
	if err := st.DeleteAccountCompliance(ctx, "acc-mongo-1"); err != nil {
		t.Fatalf("DeleteAccountCompliance: %v", err)
	}
	snapAfter, err := st.GetPolicySnapshot(ctx, "acc-mongo-1")
	if err != nil || snapAfter.Verification != nil || snapAfter.YouthMode != nil {
		t.Fatalf("expected empty compliance snapshot after cleanup, got %+v err=%v", snapAfter, err)
	}
}
