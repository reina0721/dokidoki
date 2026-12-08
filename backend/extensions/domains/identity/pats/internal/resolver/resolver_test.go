package resolver

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type fakeClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type fakeRuntimeCfg struct {
	raw []byte
}

func (f fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "pats" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type accessReader struct {
	state   api.AccountAccessState
	missing bool
	err     error
}

func (r *accessReader) LookupAccessState(context.Context, string) (api.AccountAccessState, bool, error) {
	return r.state, !r.missing, r.err
}

type fakeStore struct {
	mu           sync.Mutex
	byHash       map[string]api.TokenRecord
	findCalls    atomic.Int32
	lastUsedHits map[string]int64
	batchCalls   atomic.Int32
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		byHash:       make(map[string]api.TokenRecord),
		lastUsedHits: make(map[string]int64),
	}
}

func (s *fakeStore) CreateToken(context.Context, api.CreateTokenInput) (api.TokenRecord, error) {
	return api.TokenRecord{}, nil
}
func (s *fakeStore) ListByAccount(context.Context, string) ([]api.TokenRecord, error) {
	return nil, nil
}
func (s *fakeStore) FindByHash(_ context.Context, tokenHash string) (api.TokenRecord, bool, error) {
	s.findCalls.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byHash[tokenHash]
	return rec, ok, nil
}
func (s *fakeStore) RevokeToken(context.Context, string, string, int64) (api.TokenRecord, error) {
	return api.TokenRecord{}, nil
}
func (s *fakeStore) RevokeAllForAccount(context.Context, string, int64) error {
	return nil
}
func (s *fakeStore) BatchUpdateLastUsed(_ context.Context, updates map[string]int64) error {
	s.batchCalls.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, ts := range updates {
		if ts > s.lastUsedHits[id] {
			s.lastUsedHits[id] = ts
		}
	}
	return nil
}
func (s *fakeStore) ExportAccountData(context.Context, string) ([]api.TokenRecord, error) {
	return nil, nil
}
func (s *fakeStore) CleanupAccountData(context.Context, string) error {
	return nil
}

func TestResolveCrossInstanceRevocationAndExpiry(t *testing.T) {
	baseTime := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: baseTime}
	st := newFakeStore()

	raw, prefix, hash, err := GenerateToken(nil)
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	if !strings.HasPrefix(raw, api.TokenPrefix) || !strings.HasPrefix(prefix, api.TokenPrefix) {
		t.Fatalf("unexpected token/prefix: %q / %q", raw, prefix)
	}
	st.byHash[hash] = api.TokenRecord{
		TokenID:     "tok-1",
		AccountID:   "acct-1",
		UID:         42,
		Name:        "cli-key",
		TokenPrefix: prefix,
		TokenHash:   hash,
		Scopes:      []string{"videos:read", "feed:read"},
		ExpiresAt:   baseTime.Add(24 * time.Hour).UnixMilli(),
		CreatedAt:   baseTime.UnixMilli(),
	}

	res, err := New(Options{Restrictions: &accessReader{state: api.AccountAccessState{UID: 42}},
		Store: st,
		Clock: clk,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Non-PAT prefix rejected without hitting store.
	if _, ok, err := res.Resolve(t.Context(), "regular-session-token"); err != nil || ok {
		t.Fatalf("expected non-PAT rejection, got ok=%v err=%v", ok, err)
	}
	if st.findCalls.Load() != 0 {
		t.Fatalf("expected 0 store calls for non-PAT, got %d", st.findCalls.Load())
	}

	// Each lookup sees the latest token row.
	p1, ok, err := res.Resolve(t.Context(), raw)
	if err != nil || !ok {
		t.Fatalf("expected valid PAT resolution, got ok=%v err=%v", ok, err)
	}
	if p1.AccountID != "acct-1" || p1.UID != 42 || p1.AuthMethod != access.AuthPAT || p1.TokenID != "tok-1" || p1.SessionID != "pat:tok-1" {
		t.Fatalf("unexpected principal: %+v", p1)
	}
	if !p1.HasScope("videos:read") || p1.HasScope("videos:write") {
		t.Fatalf("unexpected scopes on principal: %q", p1.ScopeList)
	}

	if _, ok, err := res.Resolve(t.Context(), raw); err != nil || !ok {
		t.Fatalf("second resolve failed: ok=%v err=%v", ok, err)
	}
	if st.findCalls.Load() != 2 {
		t.Errorf("expected two primary reads, got %d", st.findCalls.Load())
	}

	// A different node revokes the token without local invalidation.
	revokedAt := baseTime.Add(1 * time.Minute).UnixMilli()
	rec := st.byHash[hash]
	rec.RevokedAt = &revokedAt
	st.byHash[hash] = rec

	if _, ok, err := res.Resolve(t.Context(), raw); err != nil || ok {
		t.Fatalf("expected revoked PAT rejection, got ok=%v err=%v", ok, err)
	}

	// Unrevoke and advance past ExpiresAt -> expired rejection.
	rec.RevokedAt = nil
	st.byHash[hash] = rec
	clk.Advance(25 * time.Hour)
	if _, ok, err := res.Resolve(t.Context(), raw); err != nil || ok {
		t.Fatalf("expected expired PAT rejection, got ok=%v err=%v", ok, err)
	}
}

func TestResolveDisabledViaRuntimeCfg(t *testing.T) {
	baseTime := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	st := newFakeStore()
	raw, prefix, hash, _ := GenerateToken(nil)
	st.byHash[hash] = api.TokenRecord{
		TokenID:     "tok-disabled",
		AccountID:   "acct-1",
		UID:         1,
		TokenPrefix: prefix,
		TokenHash:   hash,
		Scopes:      []string{"profile:read"},
		ExpiresAt:   baseTime.Add(time.Hour).UnixMilli(),
	}

	res, err := New(Options{Restrictions: &accessReader{state: api.AccountAccessState{UID: 42}},
		Store:      st,
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"enabled":false}`)},
		Clock:      &fakeClock{now: baseTime},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, ok, err := res.Resolve(t.Context(), raw); err != nil || ok {
		t.Fatalf("expected disabled PAT rejection, got ok=%v err=%v", ok, err)
	}
}

func TestLastUsedThrottleAndQuiesceDrain(t *testing.T) {
	baseTime := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: baseTime}
	st := newFakeStore()
	raw, prefix, hash, _ := GenerateToken(nil)
	st.byHash[hash] = api.TokenRecord{
		TokenID:     "tok-drain",
		AccountID:   "acct-2",
		UID:         7,
		TokenPrefix: prefix,
		TokenHash:   hash,
		Scopes:      []string{"feed:read"},
		ExpiresAt:   baseTime.Add(24 * time.Hour).UnixMilli(),
	}

	res, err := New(Options{Restrictions: &accessReader{state: api.AccountAccessState{UID: 42}},
		Store:         st,
		Clock:         clk,
		FlushInterval: time.Hour, // relies on Quiesce to drain deterministically
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	app, err := host.New(host.Plan{
		Units: []host.Unit{res.Unit("domains.pats.resolver")},
	}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	// Resolve alone must not mutate lastUsedAt (deferred until sessionguard accepts).
	p1, ok, err := res.Resolve(t.Context(), raw)
	if err != nil || !ok {
		t.Fatalf("first resolve failed: ok=%v err=%v", ok, err)
	}
	if err := res.FlushPending(t.Context()); err != nil {
		t.Fatalf("FlushPending after Resolve: %v", err)
	}
	if st.batchCalls.Load() != 0 {
		t.Fatalf("Resolve alone must not record lastUsedAt, batchCalls=%d", st.batchCalls.Load())
	}
	// First accepted use records pending lastUsedAt at T0.
	res.RecordUse(p1.TokenID, clk.Now().UTC().UnixMilli())
	// Second accepted use 10s later is throttled (default flush window is 60s).
	clk.Advance(10 * time.Second)
	res.RecordUse(p1.TokenID, clk.Now().UTC().UnixMilli())
	// Stop triggers Quiesce -> drains pending T0 write cleanly before returning.
	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}

	st.mu.Lock()
	gotTS := st.lastUsedHits["tok-drain"]
	st.mu.Unlock()
	if gotTS != baseTime.UnixMilli() {
		t.Fatalf("expected throttled drained lastUsedAt=%d, got %d", baseTime.UnixMilli(), gotTS)
	}
}

func TestResolveRejectsAmbiguousGrants(t *testing.T) {
	clk := &fakeClock{now: time.Unix(1770000000, 0)}
	st := newFakeStore()
	raw, _, hash, err := GenerateToken(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := New(Options{Restrictions: &accessReader{state: api.AccountAccessState{UID: 42}}, Store: st, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	for _, scopes := range [][]string{nil, {"*"}, {"videos:read videos:write"}, {"admin:all"}, {"profile:read", "*"}} {
		st.byHash[hash] = api.TokenRecord{TokenID: "tok", AccountID: "acct", UID: 1, Scopes: scopes, ExpiresAt: clk.Now().Add(time.Hour).UnixMilli()}
		if p, ok, err := res.Resolve(t.Context(), raw); err != nil || ok {
			t.Errorf("ambiguous scopes %q yielded %+v, ok=%v err=%v", scopes, p, ok, err)
		}
	}
}

func TestAccountStateReloadAndFailure(t *testing.T) {
	clk := &fakeClock{now: time.Unix(1770000000, 0)}
	st := newFakeStore()
	raw, _, hash, err := GenerateToken(nil)
	if err != nil {
		t.Fatal(err)
	}
	st.byHash[hash] = api.TokenRecord{TokenID: "token", AccountID: "acct", UID: 10, Scopes: []string{"videos:read"}, ExpiresAt: clk.Now().Add(time.Hour).UnixMilli()}
	if _, err := New(Options{Store: st, Clock: clk}); err == nil {
		t.Fatal("missing restrictions reader accepted")
	}
	reader := &accessReader{state: api.AccountAccessState{UID: 42}}
	res, err := New(Options{Store: st, Clock: clk, Restrictions: reader})
	if err != nil {
		t.Fatal(err)
	}
	resolve := func() access.Principal {
		t.Helper()
		p, ok, err := res.Resolve(t.Context(), raw)
		if err != nil || !ok || p.UID != 42 {
			t.Fatalf("principal=%+v ok=%v err=%v", p, ok, err)
		}
		return p
	}
	now := clk.Now().UnixMilli()
	if p := resolve(); p.IsBanned(now) || p.IsMuted(now) || p.IsFrozen() {
		t.Fatalf("initial=%+v", p)
	}
	reader.state.MutedUntil = new(int64)
	if !resolve().IsMuted(now) {
		t.Fatal("stale mute")
	}
	reader.state.MutedUntil = nil
	reader.state.BannedUntil = new(int64)
	if p := resolve(); !p.IsBanned(now) || p.IsMuted(now) {
		t.Fatalf("ban=%+v", p)
	}
	reader.state.BannedUntil = nil
	reader.state.LifecycleState = access.LifecycleDeactivating
	if p := resolve(); !p.IsFrozen() || p.IsBanned(now) {
		t.Fatalf("freeze=%+v", p)
	}
	reader.missing = true
	if _, ok, err := res.Resolve(t.Context(), raw); ok || err != nil {
		t.Fatalf("missing owner ok=%v err=%v", ok, err)
	}
	reader.missing = false
	reader.err = errors.New("accounts unavailable")
	if _, ok, err := res.Resolve(t.Context(), raw); ok || !errors.Is(err, reader.err) {
		t.Fatalf("unavailable owner ok=%v err=%v", ok, err)
	}
}

func TestResolvePolicyErrorsAndScopeNarrowing(t *testing.T) {
	clk := &fakeClock{now: time.Unix(1770000000, 0)}
	st := newFakeStore()
	raw, _, hash, err := GenerateToken(nil)
	if err != nil {
		t.Fatal(err)
	}
	st.byHash[hash] = api.TokenRecord{TokenID: "tok", AccountID: "account", Scopes: []string{"videos:read", "profile:read"}, ExpiresAt: clk.Now().Add(time.Hour).UnixMilli()}
	cfg := &fakeRuntimeCfg{}
	res, err := New(Options{Store: st, Clock: clk, RuntimeCfg: cfg, Restrictions: &accessReader{state: api.AccountAccessState{UID: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		raw        string
		ok, failed bool
	}{
		{`{"allowedScopes":"videos:read,profile:read"}`, true, false},
		{`{"allowedScopes":"videos:read"}`, false, false},
		{`{"allowedScopes":"*"}`, false, false},
		{`{"allowedScopes":""}`, false, false},
		{`{"enabled":"invalid"}`, false, true},
	} {
		cfg.raw = []byte(tc.raw)
		if _, ok, err := res.Resolve(t.Context(), raw); ok != tc.ok || (err != nil) != tc.failed {
			t.Errorf("policy %q resolved ok=%v err=%v", tc.raw, ok, err)
		}
	}
}
