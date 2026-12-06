package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type actorState struct {
	isNewUser bool
	isCreator bool
}

type memBackend struct {
	events       []api.Event
	actors       map[string]map[string]actorState // dayKey -> accountHash -> state
	daily        map[string]api.DailySnapshot
	cohorts      map[string]api.CohortSnapshot
	listDailyHit int
}

func newMemBackend() *memBackend {
	return &memBackend{
		actors:  map[string]map[string]actorState{},
		daily:   map[string]api.DailySnapshot{},
		cohorts: map[string]api.CohortSnapshot{},
	}
}

func (m *memBackend) InsertEvents(_ context.Context, events []api.Event) error {
	m.events = append(m.events, events...)
	return nil
}

func (m *memBackend) UpsertActiveActor(_ context.Context, dayKey, accountHash string, isNewUser, isCreator bool, _ time.Time) error {
	if m.actors[dayKey] == nil {
		m.actors[dayKey] = map[string]actorState{}
	}
	cur := m.actors[dayKey][accountHash]
	cur.isNewUser = cur.isNewUser || isNewUser
	cur.isCreator = cur.isCreator || isCreator
	m.actors[dayKey][accountHash] = cur
	return nil
}

func (m *memBackend) AggregateDayEvents(_ context.Context, dayKey string, slaTargetSeconds int64) (api.DayEventAggregate, error) {
	var matching []api.Event
	for _, ev := range m.events {
		if ev.DayKey == dayKey {
			matching = append(matching, ev)
		}
	}
	return AggregateEventsSlice(matching, slaTargetSeconds), nil
}

func (m *memBackend) CountActiveActors(_ context.Context, fromDay, toDay string) (int64, error) {
	seen := map[string]bool{}
	for day, set := range m.actors {
		if day >= fromDay && day <= toDay {
			for h := range set {
				seen[h] = true
			}
		}
	}
	return int64(len(seen)), nil
}

func (m *memBackend) CountActiveCreators(_ context.Context, dayKey string) (int64, error) {
	var n int64
	for _, st := range m.actors[dayKey] {
		if st.isCreator {
			n++
		}
	}
	return n, nil
}

func (m *memBackend) CountNewUsers(_ context.Context, dayKey string) (int64, error) {
	var n int64
	for _, st := range m.actors[dayKey] {
		if st.isNewUser {
			n++
		}
	}
	return n, nil
}

func (m *memBackend) ComputeCohortRetention(_ context.Context, cohortDay, d1Day, d7Day, d30Day string) (int64, int64, int64, int64, error) {
	var size, d1, d7, d30 int64
	for h, st := range m.actors[cohortDay] {
		if !st.isNewUser {
			continue
		}
		size++
		if _, ok := m.actors[d1Day][h]; ok {
			d1++
		}
		if _, ok := m.actors[d7Day][h]; ok {
			d7++
		}
		if _, ok := m.actors[d30Day][h]; ok {
			d30++
		}
	}
	return size, d1, d7, d30, nil
}

func (m *memBackend) SaveDailySnapshot(_ context.Context, snap api.DailySnapshot) error {
	m.daily[snap.DayKey] = snap
	return nil
}

func (m *memBackend) ListDailySnapshots(_ context.Context, fromDay, toDay string) ([]api.DailySnapshot, error) {
	m.listDailyHit++
	var keys []string
	for k := range m.daily {
		if k >= fromDay && k <= toDay {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := make([]api.DailySnapshot, 0, len(keys))
	for _, k := range keys {
		out = append(out, m.daily[k])
	}
	return out, nil
}

func (m *memBackend) SaveCohortSnapshot(_ context.Context, snap api.CohortSnapshot) error {
	m.cohorts[snap.CohortDay] = snap
	return nil
}

func (m *memBackend) ListCohortSnapshots(_ context.Context, fromDay, toDay string) ([]api.CohortSnapshot, error) {
	var keys []string
	for k := range m.cohorts {
		if k >= fromDay && k <= toDay {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := make([]api.CohortSnapshot, 0, len(keys))
	for _, k := range keys {
		out = append(out, m.cohorts[k])
	}
	return out, nil
}

type fakeHotCacheFactory struct{ ns *fakeHotCacheNS }

func (f fakeHotCacheFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) {
	return f.ns, nil
}

type fakeHotCacheNS struct {
	data map[string]any
}

func (n *fakeHotCacheNS) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if v, ok := n.data[key]; ok {
		return v, nil
	}
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	n.data[key] = e.Value
	return e.Value, nil
}
func (n *fakeHotCacheNS) Get(_ context.Context, key string) (any, bool) {
	v, ok := n.data[key]
	return v, ok
}
func (n *fakeHotCacheNS) Set(_ context.Context, key string, e hotcache.Entry) { n.data[key] = e.Value }
func (n *fakeHotCacheNS) Delete(key string)                                   { delete(n.data, key) }
func (n *fakeHotCacheNS) Purge()                                              { clear(n.data) }

func TestServiceHashesPIIAggregatesEventsAndInvalidatesCache(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	backend := newMemBackend()
	cacheNS := &fakeHotCacheNS{data: map[string]any{}}
	svc, err := NewService(Options{
		Backend:  backend,
		HotCache: fakeHotCacheFactory{ns: cacheNS},
		Clock:    fixedClock{now: now},
	})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	// Raw account IDs are hashed before persistence; never stored verbatim.
	n, err := svc.RecordBatch(t.Context(), []api.Event{
		{
			DayKey:    "2026-12-01",
			Category:  api.CategoryActivity,
			Metric:    api.MetricNewUser,
			ActorHash: "raw-account-alice",
		},
		{
			DayKey:    "2026-12-01",
			Category:  api.CategoryContentCreated,
			Metric:    "video",
			Dimension: "video",
			ActorHash: "raw-account-alice",
			Value:     2,
		},
		{
			DayKey:          "2026-12-01",
			Category:        api.CategoryModeration,
			Metric:          api.MetricResolved,
			Value:           3,
			DurationSeconds: 2400, // exceeds 1800s SLA target
		},
		{
			DayKey:   "2026-12-01",
			Category: api.CategoryRevenue,
			Metric:   api.MetricGrossCents,
			Value:    9900,
		},
	})
	if err != nil || n != 4 {
		t.Fatalf("RecordBatch failed: n=%d err=%v", n, err)
	}
	for _, ev := range backend.events {
		if ev.ActorHash == "raw-account-alice" {
			t.Fatal("raw PII leaked into stored events")
		}
		if ev.ActorHash != "" && !api.IsHashedActor(ev.ActorHash) {
			t.Fatalf("expected 64-hex actor hash, got %q", ev.ActorHash)
		}
	}

	// Alice returns on D+1 (2026-12-02) and D+7 (2026-12-08).
	if err := svc.RecordActiveActor(t.Context(), "2026-12-02", "raw-account-alice", false, false); err != nil {
		t.Fatalf("RecordActiveActor D1 failed: %v", err)
	}
	if err := svc.RecordActiveActor(t.Context(), "2026-12-08", "raw-account-alice", false, false); err != nil {
		t.Fatalf("RecordActiveActor D7 failed: %v", err)
	}

	size, d1, d7, d30, err := svc.ComputeCohortRetention(t.Context(), "2026-12-01", "2026-12-02", "2026-12-08", "2026-12-31")
	if err != nil || size != 1 || d1 != 1 || d7 != 1 || d30 != 0 {
		t.Fatalf("unexpected cohort retention: size=%d d1=%d d7=%d d30=%d err=%v", size, d1, d7, d30, err)
	}

	agg, err := svc.AggregateDayEvents(t.Context(), "2026-12-01", 1800)
	if err != nil {
		t.Fatalf("AggregateDayEvents failed: %v", err)
	}
	if agg.ContentCreated["video"] != 2 || agg.ModerationResolved != 3 || agg.ModerationBreachedSLA != 3 || agg.RevenueGrossCents != 9900 {
		t.Fatalf("unexpected aggregate: %+v", agg)
	}

	// Verify bounded hotcache hit and purge on write.
	if err := svc.SaveDailySnapshot(t.Context(), api.DailySnapshot{DayKey: "2026-12-01", DAU: 1}); err != nil {
		t.Fatalf("SaveDailySnapshot failed: %v", err)
	}
	_, _ = svc.ListDailySnapshots(t.Context(), "2026-12-01", "2026-12-01")
	_, _ = svc.ListDailySnapshots(t.Context(), "2026-12-01", "2026-12-01")
	if backend.listDailyHit != 1 {
		t.Fatalf("expected 1 backend read via hotcache hit, got %d", backend.listDailyHit)
	}
	if err := svc.SaveDailySnapshot(t.Context(), api.DailySnapshot{DayKey: "2026-12-01", DAU: 5}); err != nil {
		t.Fatalf("second SaveDailySnapshot failed: %v", err)
	}
	snaps, _ := svc.ListDailySnapshots(t.Context(), "2026-12-01", "2026-12-01")
	if backend.listDailyHit != 2 || len(snaps) != 1 || snaps[0].DAU != 5 {
		t.Fatalf("expected cache purge after write, hits=%d snaps=%+v", backend.listDailyHit, snaps)
	}
}
