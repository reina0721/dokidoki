package antifraud

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/signal"
)

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

type testRuntimeCfg struct{ raw []byte }

func (r testRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != "riskcontrol" || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

type memStore struct {
	mu          sync.Mutex
	events      []api.TelemetryEvent
	incidents   map[string]api.Incident
	claimed     map[string]bool
	byDedupe    map[string]string
	quarantined map[string]api.QuarantinedActor
	seq         int
}

func newMemStore() *memStore {
	return &memStore{
		incidents:   make(map[string]api.Incident),
		claimed:     make(map[string]bool),
		byDedupe:    make(map[string]string),
		quarantined: make(map[string]api.QuarantinedActor),
	}
}

func (m *memStore) InsertTelemetryEvents(_ context.Context, events []api.TelemetryEvent) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(events))
	for _, ev := range events {
		m.seq++
		if ev.EventID == "" {
			ev.EventID = fmt.Sprintf("ev-%d", m.seq)
		}
		m.events = append(m.events, ev)
		ids = append(ids, ev.EventID)
	}
	return ids, nil
}

func (m *memStore) ListTelemetryEvents(_ context.Context, sinceMillis, untilMillis int64, limit int) ([]api.TelemetryEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.TelemetryEvent
	for _, ev := range m.events {
		if ev.OccurredAt >= sinceMillis && ev.OccurredAt <= untilMillis {
			out = append(out, ev)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *memStore) UpsertDetectedIncident(_ context.Context, inc api.Incident) (api.Incident, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if inc.DedupeKey != "" {
		if existingID, ok := m.byDedupe[inc.DedupeKey]; ok {
			existing := m.incidents[existingID]
			if existing.Status != api.IncidentStatusDetected {
				return existing, false, nil
			}
			existing.EstimatedFakeDelta = inc.EstimatedFakeDelta
			existing.SuspectAccountIDs = inc.SuspectAccountIDs
			existing.SuspectPeerPrefixes = inc.SuspectPeerPrefixes
			existing.Confidence = inc.Confidence
			existing.Reason = inc.Reason
			existing.UpdatedAt = inc.UpdatedAt
			m.incidents[existingID] = existing
			return existing, false, nil
		}
	}
	m.seq++
	if inc.IncidentID == "" {
		inc.IncidentID = fmt.Sprintf("inc-%d", m.seq)
	}
	if inc.Status == "" {
		inc.Status = api.IncidentStatusDetected
	}
	m.incidents[inc.IncidentID] = inc
	if inc.DedupeKey != "" {
		m.byDedupe[inc.DedupeKey] = inc.IncidentID
	}
	return inc, true, nil
}

func (m *memStore) GetIncident(_ context.Context, incidentID string) (api.Incident, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inc, ok := m.incidents[incidentID]
	return inc, ok, nil
}

func (m *memStore) ListIncidents(_ context.Context, filter api.IncidentFilter) ([]api.Incident, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.Incident
	for _, inc := range m.incidents {
		if filter.Status != "" && inc.Status != filter.Status {
			continue
		}
		if filter.Kind != "" && inc.Kind != filter.Kind {
			continue
		}
		rows = append(rows, inc)
	}
	return rows, int64(len(rows)), nil
}

func (m *memStore) ClaimIncidentRollback(_ context.Context, incidentID string, nowMillis int64) (api.Incident, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inc, ok := m.incidents[incidentID]
	if !ok {
		return api.Incident{}, false, api.ErrNotFound
	}
	if inc.Status == api.IncidentStatusRolledBack && inc.RollbackApplied {
		return inc, true, nil
	}
	if inc.Status != api.IncidentStatusDetected {
		return api.Incident{}, false, api.ErrInvalidState
	}
	if m.claimed[incidentID] {
		return api.Incident{}, false, api.ErrConflict
	}
	m.claimed[incidentID] = true
	inc.UpdatedAt = nowMillis
	m.incidents[incidentID] = inc
	return inc, false, nil
}

func (m *memStore) CompleteIncidentRollback(_ context.Context, incidentID string, delta int64, hookKind, actorID, note string, nowMillis int64) (api.Incident, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inc, ok := m.incidents[incidentID]
	if !ok {
		return api.Incident{}, api.ErrNotFound
	}
	m.claimed[incidentID] = false
	inc.Status = api.IncidentStatusRolledBack
	inc.RollbackApplied = true
	inc.RollbackDelta = delta
	inc.RollbackHookKind = hookKind
	ts := nowMillis
	inc.ResolvedAt = &ts
	inc.ResolvedBy = actorID
	inc.ResolutionNote = note
	inc.UpdatedAt = nowMillis
	m.incidents[incidentID] = inc
	return inc, nil
}

func (m *memStore) ReleaseIncidentRollbackClaim(_ context.Context, incidentID string, nowMillis int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.claimed[incidentID] = false
	if inc, ok := m.incidents[incidentID]; ok {
		inc.UpdatedAt = nowMillis
		m.incidents[incidentID] = inc
	}
	return nil
}

func (m *memStore) DismissIncident(_ context.Context, incidentID, actorID, note string, nowMillis int64) (api.Incident, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inc, ok := m.incidents[incidentID]
	if !ok {
		return api.Incident{}, api.ErrNotFound
	}
	if inc.Status != api.IncidentStatusDetected {
		return api.Incident{}, api.ErrInvalidState
	}
	if m.claimed[incidentID] {
		return api.Incident{}, api.ErrConflict
	}
	inc.Status = api.IncidentStatusDismissed
	ts := nowMillis
	inc.ResolvedAt = &ts
	inc.ResolvedBy = actorID
	inc.ResolutionNote = note
	inc.UpdatedAt = nowMillis
	m.incidents[incidentID] = inc
	return inc, nil
}

func (m *memStore) UpsertQuarantinedActor(_ context.Context, actor api.QuarantinedActor) (api.QuarantinedActor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quarantined[actor.ActorKey] = actor
	return actor, nil
}

func (m *memStore) IsAnyActorQuarantined(_ context.Context, actorKeys []string, nowMillis int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range actorKeys {
		if actor, ok := m.quarantined[k]; ok {
			if actor.ExpiresAt == nil || *actor.ExpiresAt > nowMillis {
				return true, nil
			}
		}
	}
	return false, nil
}

func (m *memStore) ListQuarantinedActors(_ context.Context, _ api.QuarantinedFilter) ([]api.QuarantinedActor, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := slices.Sorted(maps.Keys(m.quarantined))
	out := make([]api.QuarantinedActor, 0, len(keys))
	for _, k := range keys {
		out = append(out, m.quarantined[k])
	}
	return out, int64(len(out)), nil
}

func (m *memStore) DeleteQuarantinedActor(_ context.Context, actorKey string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.quarantined[actorKey]; !ok {
		return false, nil
	}
	delete(m.quarantined, actorKey)
	return true, nil
}

func TestDetectViewSpikeAndNoOrganicFalsePositive(t *testing.T) {
	windowEnd := time.Date(2026, 12, 6, 14, 0, 0, 0, time.UTC).UnixMilli()
	windowStart := windowEnd - 60*60*1000
	cfg := config.Defaults()

	var events []api.TelemetryEvent
	// 1) Organic viral video: 40 views from 40 unique IPs in 40 different /24 subnets and diverse UAs.
	for i := range 40 {
		ip := fmt.Sprintf("10.%d.%d.12", i/20+1, i%250+1)
		ua := fmt.Sprintf("Mozilla/5.0 Browser/%d", i)
		events = append(events, api.TelemetryEvent{
			Kind:          api.EventKindView,
			TargetKind:    "video",
			TargetID:      "vid-organic",
			RemotePeer:    ip,
			PeerPrefix:    signal.PeerPrefix(ip),
			UserAgent:     ua,
			UAFingerprint: signal.UAFingerprint(ua),
			OccurredAt:    windowStart + int64(i)*60000,
		})
	}

	// 2) Fraudulent view spike: 6 baseline views in prior hour, then 55 views in current hour from 2 IPs in same /24!
	for i := range 6 {
		ip := fmt.Sprintf("192.0.2.%d", i+1)
		events = append(events, api.TelemetryEvent{
			Kind:       api.EventKindView,
			TargetKind: "video",
			TargetID:   "vid-bot-views",
			RemotePeer: ip,
			PeerPrefix: signal.PeerPrefix(ip),
			OccurredAt: windowStart - 30*60*1000 + int64(i)*10000,
		})
	}
	botUA := "HeadlessBot/1.0"
	for i := range 55 {
		ip := fmt.Sprintf("198.51.100.%d", (i%2)+10)
		events = append(events, api.TelemetryEvent{
			Kind:           api.EventKindView,
			TargetKind:     "video",
			TargetID:       "vid-bot-views",
			ActorAccountID: fmt.Sprintf("bot-v-%d", i%3),
			RemotePeer:     ip,
			PeerPrefix:     signal.PeerPrefix(ip),
			UserAgent:      botUA,
			UAFingerprint:  signal.UAFingerprint(botUA),
			OccurredAt:     windowStart + int64(i)*1000,
		})
	}

	incidents := AnalyzeWindow(events, cfg, windowStart, windowEnd)
	if len(incidents) != 1 {
		t.Fatalf("expected exactly 1 view spike incident, got %d: %+v", len(incidents), incidents)
	}
	inc := incidents[0]
	if inc.Kind != api.IncidentKindFakeViews || inc.TargetID != "vid-bot-views" {
		t.Fatalf("unexpected incident: %+v", inc)
	}
	if inc.EstimatedFakeDelta < 45 || inc.Confidence < 0.85 {
		t.Fatalf("expected high fake delta and confidence >= 0.85, got delta=%d conf=%.3f", inc.EstimatedFakeDelta, inc.Confidence)
	}
	if len(inc.SuspectAccountIDs) != 3 || len(inc.SuspectPeerPrefixes) != 1 || inc.SuspectPeerPrefixes[0] != "198.51.100.0/24" {
		t.Fatalf("unexpected suspects: accts=%v prefixes=%v", inc.SuspectAccountIDs, inc.SuspectPeerPrefixes)
	}
}

func TestDetectBotFarmClustersAndIgnoreOrganicNATUsers(t *testing.T) {
	windowEnd := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC).UnixMilli()
	windowStart := windowEnd - 60*60*1000
	cfg := config.Defaults()

	var events []api.TelemetryEvent
	// 1) Bot-farm coordinated fake likes: 8 accounts from 203.0.113.0/24, identical UA, firing every 1.0s!
	botUA := "CustomScraper/9.9"
	for i := range 8 {
		ip := fmt.Sprintf("203.0.113.%d", i+10)
		events = append(events, api.TelemetryEvent{
			Kind:           api.EventKindLike,
			TargetKind:     "video",
			TargetID:       "vid-like-farm",
			ActorAccountID: fmt.Sprintf("bot-like-%d", i+1),
			RemotePeer:     ip,
			PeerPrefix:     signal.PeerPrefix(ip),
			UserAgent:      botUA,
			UAFingerprint:  signal.UAFingerprint(botUA),
			OccurredAt:     windowStart + 10_000 + int64(i)*1000,
		})
	}

	// 2) Bot-farm coordinated fake follows: 6 accounts from 198.51.100.0/24, identical UA, firing every 400ms!
	for i := range 6 {
		ip := fmt.Sprintf("198.51.100.%d", i+20)
		events = append(events, api.TelemetryEvent{
			Kind:           api.EventKindFollow,
			TargetKind:     "creator",
			TargetID:       "creator-farmed",
			ActorAccountID: fmt.Sprintf("bot-follow-%d", i+1),
			RemotePeer:     ip,
			PeerPrefix:     signal.PeerPrefix(ip),
			UserAgent:      botUA,
			UAFingerprint:  signal.UAFingerprint(botUA),
			OccurredAt:     windowStart + 20_000 + int64(i)*400,
		})
	}

	// 3) Organic campus NAT users sharing 192.0.2.0/24 & Chrome UA with irregular high-entropy arrival times over 50m!
	campusOffsets := []int64{0, 3_000, 48_000, 220_000, 950_000, 2_800_000}
	chromeUA := "Mozilla/5.0 Chrome/130.0"
	for i, off := range campusOffsets {
		ip := fmt.Sprintf("192.0.2.%d", i+5)
		events = append(events, api.TelemetryEvent{
			Kind:           api.EventKindLike,
			TargetKind:     "video",
			TargetID:       "vid-organic-nat",
			ActorAccountID: fmt.Sprintf("student-%d", i+1),
			RemotePeer:     ip,
			PeerPrefix:     signal.PeerPrefix(ip),
			UserAgent:      chromeUA,
			UAFingerprint:  signal.UAFingerprint(chromeUA),
			OccurredAt:     windowStart + off,
		})
	}

	incidents := AnalyzeWindow(events, cfg, windowStart, windowEnd)
	if len(incidents) != 2 {
		t.Fatalf("expected 2 bot-farm incidents (fake_likes + fake_follows), got %d: %+v", len(incidents), incidents)
	}
	byKind := map[string]api.Incident{}
	for _, inc := range incidents {
		byKind[inc.Kind] = inc
	}
	likeInc, ok := byKind[api.IncidentKindFakeLikes]
	if !ok || likeInc.TargetID != "vid-like-farm" || likeInc.EstimatedFakeDelta != 8 || likeInc.Confidence < 0.85 {
		t.Fatalf("unexpected fake_likes incident: %+v", likeInc)
	}
	followInc, ok := byKind[api.IncidentKindFakeFollows]
	if !ok || followInc.TargetID != "creator-farmed" || followInc.EstimatedFakeDelta != 6 || followInc.Confidence < 0.85 {
		t.Fatalf("unexpected fake_follows incident: %+v", followInc)
	}
}

func TestSweepAutoRollbackIdempotencyQuarantineAndRetry(t *testing.T) {
	now := time.Date(2026, 12, 6, 16, 0, 0, 0, time.UTC)
	st := newMemStore()

	botUA := "BotFarm/2.0"
	for i := range 7 {
		ip := fmt.Sprintf("203.0.113.%d", i+1)
		_, _ = st.InsertTelemetryEvents(context.Background(), []api.TelemetryEvent{{
			Kind:           api.EventKindLike,
			TargetKind:     "video",
			TargetID:       "vid-target",
			ActorAccountID: fmt.Sprintf("bot-%d", i+1),
			RemotePeer:     ip,
			PeerPrefix:     signal.PeerPrefix(ip),
			UserAgent:      botUA,
			UAFingerprint:  signal.UAFingerprint(botUA),
			OccurredAt:     now.Add(-5*time.Minute).UnixMilli() + int64(i)*500,
		}})
	}

	var rollbackCalls int
	var rolledBackTarget string
	var rolledBackDelta int64
	hooks := registry.NewRollbackHooks()
	if err := hooks.AddCounterRollbackHook(content.CounterRollbackHook{
		Kind: "video.likes",
		Rollback: func(_ context.Context, targetID string, delta int64, _ string) error {
			rollbackCalls++
			rolledBackTarget = targetID
			rolledBackDelta = delta
			return nil
		},
	}); err != nil {
		t.Fatalf("AddCounterRollbackHook: %v", err)
	}

	svc := &Service{
		Store:      st,
		Hooks:      hooks.Seal(),
		RuntimeCfg: testRuntimeCfg{raw: []byte(`{"autoRollbackEnabled":true,"autoRollbackConfidence":0.85}`)},
		Clock:      testClock{now: now},
	}

	// First sweep detects incident, auto-rolls back via hook, and quarantines suspects.
	summary1, err := svc.Sweep(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sweep 1: %v", err)
	}
	if summary1.IncidentsCreated != 1 || summary1.AutoRolledBack != 1 || summary1.ActorsQuarantined != 8 {
		t.Fatalf("unexpected sweep1 summary: %+v", summary1)
	}
	if rollbackCalls != 1 || rolledBackTarget != "vid-target" || rolledBackDelta != 7 {
		t.Fatalf("rollback hook called %d times target=%s delta=%d", rollbackCalls, rolledBackTarget, rolledBackDelta)
	}

	// Second sweep in same window must be completely idempotent (no duplicate rollback!).
	summary2, err := svc.Sweep(context.Background(), nil)
	if err != nil {
		t.Fatalf("Sweep 2: %v", err)
	}
	if summary2.IncidentsCreated != 0 || summary2.AutoRolledBack != 0 || rollbackCalls != 1 {
		t.Fatalf("second sweep must not re-rollback: summary=%+v calls=%d", summary2, rollbackCalls)
	}

	// Manual replay of RollbackIncident must also be idempotent!
	incs, _, _ := st.ListIncidents(context.Background(), api.IncidentFilter{})
	out, err := svc.RollbackIncident(context.Background(), incs[0].IncidentID, "admin-1", "manual replay")
	if err != nil || out.Applied || !out.AlreadyRolledBack || rollbackCalls != 1 {
		t.Fatalf("expected idempotent replay: out=%+v err=%v calls=%d", out, err, rollbackCalls)
	}

	// Verify bot account & subnet prefix were quarantined.
	if flagged, _ := st.IsAnyActorQuarantined(context.Background(), []string{"account:bot-1"}, now.UnixMilli()); !flagged {
		t.Fatal("expected bot-1 to be quarantined")
	}
	if flagged, _ := st.IsAnyActorQuarantined(context.Background(), []string{"prefix:203.0.113.0/24"}, now.UnixMilli()); !flagged {
		t.Fatal("expected 203.0.113.0/24 prefix to be quarantined")
	}
}

func TestRollbackHookFailureReleasesClaimForRetry(t *testing.T) {
	now := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)
	st := newMemStore()
	saved, _, _ := st.UpsertDetectedIncident(context.Background(), api.Incident{
		Kind:               api.IncidentKindFakeViews,
		TargetKind:         "video",
		TargetID:           "vid-retry",
		EstimatedFakeDelta: 42,
		Confidence:         0.92,
		Status:             api.IncidentStatusDetected,
		DetectedAt:         now.UnixMilli(),
	})

	failOnce := true
	calls := 0
	hooks := registry.NewRollbackHooks()
	_ = hooks.AddCounterRollbackHook(content.CounterRollbackHook{
		Kind: "video.views",
		Rollback: func(context.Context, string, int64, string) error {
			calls++
			if failOnce {
				failOnce = false
				return errors.New("transient backend error")
			}
			return nil
		},
	})
	svc := &Service{Store: st, Hooks: hooks.Seal(), Clock: testClock{now: now}}

	if _, err := svc.RollbackIncident(context.Background(), saved.IncidentID, "admin-1", "first try"); err == nil {
		t.Fatal("expected transient failure on first try")
	}
	out, err := svc.RollbackIncident(context.Background(), saved.IncidentID, "admin-1", "second try")
	if err != nil || !out.Applied || out.AlreadyRolledBack || calls != 2 || out.Incident.Status != api.IncidentStatusRolledBack {
		t.Fatalf("expected retry to succeed: out=%+v err=%v calls=%d", out, err, calls)
	}
}
