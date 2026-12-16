package store

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type fixedJumpPolicy struct {
	fn func(int64) int64
}

func (p fixedJumpPolicy) NextEligible(c int64) int64 { return p.fn(c) }

type fakeCacheNamespace struct {
	entries map[string]hotcache.Entry
	deletes []string
	purges  int
}

func newFakeCacheNamespace() *fakeCacheNamespace {
	return &fakeCacheNamespace{entries: map[string]hotcache.Entry{}}
}

func (f *fakeCacheNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if e, ok := f.entries[key]; ok {
		return e.Value, nil
	}
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	if e.TTL >= 0 {
		f.entries[key] = e
	}
	return e.Value, nil
}
func (f *fakeCacheNamespace) Get(_ context.Context, key string) (any, bool) {
	e, ok := f.entries[key]
	return e.Value, ok
}
func (f *fakeCacheNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	f.entries[key] = entry
}
func (f *fakeCacheNamespace) Delete(key string) {
	delete(f.entries, key)
	f.deletes = append(f.deletes, key)
}
func (f *fakeCacheNamespace) Purge() {
	clear(f.entries)
	f.purges++
}

type fakeCacheFactory struct{ ns *fakeCacheNamespace }

func (f fakeCacheFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) { return f.ns, nil }

func TestSwapUIDValidationBounds(t *testing.T) {
	s := New(nil)
	for _, tc := range []struct {
		accountID string
		uid       int64
	}{
		{"", 100},
		{"acc-1", 0},
		{"acc-1", -5},
		{"acc-1", identifier.MaxUID + 1},
	} {
		if _, err := s.SwapUID(context.Background(), tc.accountID, tc.uid); !api.IsInvalidUID(err) {
			t.Errorf("SwapUID(%q, %d) err=%v, want InvalidUID", tc.accountID, tc.uid, err)
		}
	}
}

func TestNextUIDHonorsInjectedJumpPolicyAndSwapUIDAtomic(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", Schema())
	cacheNS := newFakeCacheNamespace()
	s, err := NewWithCache(ds, fakeCacheFactory{ns: cacheNS}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.WithJumpPolicy(fixedJumpPolicy{fn: func(c int64) int64 {
		if c >= 1 && c <= 10 {
			return 11
		}
		return c
	}})

	if err := ds.WithinTx(ctx, func(tx context.Context) error {
		uid, err := s.NextUID(tx)
		if err != nil {
			return err
		}
		if uid != 11 {
			t.Fatalf("NextUID = %d, want 11", uid)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Seed two accounts and one active session to test SwapUID + conflict + L1 invalidation.
	if err := ds.Collection("user-auths").InsertMany(ctx, []any{
		map[string]any{"UUID": "acc-swap-1", "uid": int64(101), "email": "a@example.com", "emailLowerCase": "a@example.com"},
		map[string]any{"UUID": "acc-swap-2", "uid": int64(202), "email": "b@example.com", "emailLowerCase": "b@example.com"},
	}, true); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := s.CreateSession(ctx, "acc-swap-1", 101, "raw-tok-1", "ua", now, now+60_000); err != nil {
		t.Fatal(err)
	}
	pBefore, ok, err := s.ResolveSession(ctx, "raw-tok-1")
	if err != nil || !ok || pBefore.UID != 101 {
		t.Fatalf("ResolveSession before swap = (%+v, %v, %v)", pBefore, ok, err)
	}

	// Swapping to an existing UID held by acc-swap-2 must fail with UIDConflict.
	if _, err := s.SwapUID(ctx, "acc-swap-1", 202); !api.IsUIDConflict(err) {
		t.Fatalf("expected UIDConflict, got %v", err)
	}

	// Swapping missing account must fail with AccountMissing.
	if _, err := s.SwapUID(ctx, "acc-missing", 888); !api.IsMissing(err) {
		t.Fatalf("expected AccountMissing, got %v", err)
	}

	// Valid swap updates UID, preserves immutable UUID, invalidates L1 session cache!
	oldUID, err := s.SwapUID(ctx, "acc-swap-1", 888)
	if err != nil || oldUID != 101 {
		t.Fatalf("SwapUID = (%d, %v), want (101, nil)", oldUID, err)
	}
	if len(cacheNS.deletes) == 0 && cacheNS.purges == 0 {
		t.Fatal("expected L1 session cache invalidation on SwapUID")
	}
	pAfter, ok, err := s.ResolveSession(ctx, "raw-tok-1")
	if err != nil || !ok || pAfter.UID != 888 || pAfter.AccountID != "acc-swap-1" {
		t.Fatalf("ResolveSession after swap = (%+v, %v, %v)", pAfter, ok, err)
	}

	// FoundingUID preserves original birth UID (101) even across multiple swaps (101 -> 888 -> 77),
	// while an unswapped account (acc-swap-2) reports its birth UID (202) with swapped=false.
	originView, ok := s.Directory().(interface {
		FoundingUID(context.Context, string) (int64, bool, bool, error)
	})
	if !ok {
		t.Fatal("Directory() must implement FoundingUID")
	}
	if _, err := s.SwapUID(ctx, "acc-swap-1", 77); err != nil {
		t.Fatalf("second SwapUID: %v", err)
	}
	orig1, swapped1, found1, err := originView.FoundingUID(ctx, "acc-swap-1")
	if err != nil || !found1 || !swapped1 || orig1 != 101 {
		t.Fatalf("FoundingUID(acc-swap-1) = (%d, swapped=%v, found=%v, err=%v), want (101, true, true, nil)", orig1, swapped1, found1, err)
	}
	orig2, swapped2, found2, err := originView.FoundingUID(ctx, "acc-swap-2")
	if err != nil || !found2 || swapped2 || orig2 != 202 {
		t.Fatalf("FoundingUID(acc-swap-2) = (%d, swapped=%v, found=%v, err=%v), want (202, false, true, nil)", orig2, swapped2, found2, err)
	}
}
