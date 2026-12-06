package worker

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/collector"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type actorFlags struct {
	newUser bool
	creator bool
}

type stubStore struct {
	actors  map[string]map[string]actorFlags
	aggBy   map[string]api.DayEventAggregate
	daily   map[string]api.DailySnapshot
	cohorts map[string]api.CohortSnapshot
}

func newStubStore() *stubStore {
	return &stubStore{
		actors:  map[string]map[string]actorFlags{},
		aggBy:   map[string]api.DayEventAggregate{},
		daily:   map[string]api.DailySnapshot{},
		cohorts: map[string]api.CohortSnapshot{},
	}
}

func (s *stubStore) addActor(day, id string, newUser, creator bool) {
	if s.actors[day] == nil {
		s.actors[day] = map[string]actorFlags{}
	}
	h := api.HashActor(id)
	cur := s.actors[day][h]
	cur.newUser = cur.newUser || newUser
	cur.creator = cur.creator || creator
	s.actors[day][h] = cur
}

func (s *stubStore) RecordEvent(context.Context, api.Event) error           { return nil }
func (s *stubStore) RecordBatch(context.Context, []api.Event) (int, error)  { return 0, nil }
func (s *stubStore) RecordActiveActor(context.Context, string, string, bool, bool) error {
	return nil
}

func (s *stubStore) AggregateDayEvents(_ context.Context, dayKey string, _ int64) (api.DayEventAggregate, error) {
	return s.aggBy[dayKey], nil
}

func (s *stubStore) CountActiveActors(_ context.Context, fromDay, toDay string) (int64, error) {
	seen := map[string]bool{}
	for d, set := range s.actors {
		if d >= fromDay && d <= toDay {
			for h := range set {
				seen[h] = true
			}
		}
	}
	return int64(len(seen)), nil
}

func (s *stubStore) CountActiveCreators(_ context.Context, dayKey string) (int64, error) {
	var n int64
	for _, st := range s.actors[dayKey] {
		if st.creator {
			n++
		}
	}
	return n, nil
}

func (s *stubStore) CountNewUsers(_ context.Context, dayKey string) (int64, error) {
	var n int64
	for _, st := range s.actors[dayKey] {
		if st.newUser {
			n++
		}
	}
	return n, nil
}

func (s *stubStore) ComputeCohortRetention(_ context.Context, cohortDay, d1Day, d7Day, d30Day string) (int64, int64, int64, int64, error) {
	var size, d1, d7, d30 int64
	for h, st := range s.actors[cohortDay] {
		if !st.newUser {
			continue
		}
		size++
		if _, ok := s.actors[d1Day][h]; ok {
			d1++
		}
		if _, ok := s.actors[d7Day][h]; ok {
			d7++
		}
		if _, ok := s.actors[d30Day][h]; ok {
			d30++
		}
	}
	return size, d1, d7, d30, nil
}

func (s *stubStore) SaveDailySnapshot(_ context.Context, snap api.DailySnapshot) error {
	s.daily[snap.DayKey] = snap
	return nil
}

func (s *stubStore) ListDailySnapshots(_ context.Context, fromDay, toDay string) ([]api.DailySnapshot, error) {
	var keys []string
	for k := range s.daily {
		if k >= fromDay && k <= toDay {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := make([]api.DailySnapshot, 0, len(keys))
	for _, k := range keys {
		out = append(out, s.daily[k])
	}
	return out, nil
}

func (s *stubStore) SaveCohortSnapshot(_ context.Context, snap api.CohortSnapshot) error {
	s.cohorts[snap.CohortDay] = snap
	return nil
}

func (s *stubStore) ListCohortSnapshots(_ context.Context, fromDay, toDay string) ([]api.CohortSnapshot, error) {
	var keys []string
	for k := range s.cohorts {
		if k >= fromDay && k <= toDay {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := make([]api.CohortSnapshot, 0, len(keys))
	for _, k := range keys {
		out = append(out, s.cohorts[k])
	}
	return out, nil
}

type disabledCfgReader struct{}

func (disabledCfgReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns == "analytics" {
		return []byte(`{"enabled": false}`), 1, true, nil
	}
	return nil, 0, false, nil
}

func TestRollupDayComputesDAUMAUCohortsAndPassiveCollectorBacklog(t *testing.T) {
	now := time.Date(2026, 12, 6, 16, 0, 0, 0, time.UTC)
	st := newStubStore()
	// 2026-12-05: 2 new users (u1, u2); u1 is creator.
	st.addActor("2026-12-05", "u1", true, true)
	st.addActor("2026-12-05", "u2", true, false)
	// 2026-12-06: u1 returns (D1 retained for 12-05 cohort!) + new user u3.
	st.addActor("2026-12-06", "u1", false, true)
	st.addActor("2026-12-06", "u3", true, false)

	st.aggBy["2026-12-06"] = api.DayEventAggregate{
		ContentCreated:         map[string]int64{"video": 3, "article": 2},
		ContentCreatedTotal:    5,
		ContentConsumed:        api.ContentConsumedBreakdown{Views: 100, Plays: 80, Reads: 20, Total: 200},
		Interactions:           45,
		ModerationBacklog:      10,
		ModerationResolved:     4,
		ModerationTotalSLASecs: 3600,
		ModerationBreachedSLA:  1,
		RevenueGrossCents:      12000,
		CoinIssued:             5000,
		CoinSpent:              3000,
	}

	cols := collector.NewCollectors()
	if err := cols.AddCollector(api.CollectorSpec{
		Name: "moderation",
		Collect: func(context.Context, string) (map[string]int64, error) {
			return map[string]int64{"moderation.backlog": 27}, nil
		},
	}); err != nil {
		t.Fatalf("AddCollector: %v", err)
	}

	w := &RollupWorker{
		Store:      st,
		Collectors: cols.Seal(),
		Clock:      fixedClock{now: now},
	}

	res, err := w.RollupDay(t.Context(), "2026-12-06")
	if err != nil {
		t.Fatalf("RollupDay failed: %v", err)
	}
	if res.Daily.DAU != 2 || res.Daily.MAU != 3 || res.Daily.NewUsers != 1 || res.Daily.ActiveCreators != 1 {
		t.Fatalf("unexpected DAU/MAU/creators: %+v", res.Daily)
	}
	if res.Daily.ModerationBacklog != 27 || res.Daily.ModerationAvgSLASeconds != 900 || res.Daily.ModerationBreachedSLA != 1 {
		t.Fatalf("unexpected moderation metrics: %+v", res.Daily)
	}
	c05, ok := st.cohorts["2026-12-05"]
	if !ok || c05.CohortSize != 2 || c05.D1Retained != 1 || c05.D1Rate != 0.5 {
		t.Fatalf("unexpected 2026-12-05 cohort retention: %+v", c05)
	}

	// Verify HandlerSpec & ScheduleSpec metadata.
	if spec := w.HandlerSpec(); spec.ID != HandlerID || spec.Kind != JobKind {
		t.Fatalf("unexpected HandlerSpec: %+v", spec)
	}
	if sched := ScheduleSpec(); sched.ID != ScheduleID || sched.Kind != JobKind {
		t.Fatalf("unexpected ScheduleSpec: %+v", sched)
	}

	// Disabled worker skips scheduled run and rejects on-demand rollup with ErrDisabled.
	disabled := &RollupWorker{Store: st, RuntimeCfg: disabledCfgReader{}, Clock: fixedClock{now: now}}
	if _, err := disabled.RollupDay(t.Context(), "2026-12-06"); !errors.Is(err, api.ErrDisabled) {
		t.Fatalf("expected ErrDisabled, got %v", err)
	}
	if summary, err := disabled.RunScheduled(t.Context(), nil); err != nil || summary.DaysComputed != 0 {
		t.Fatalf("expected disabled scheduled rollup no-op, got summary=%+v err=%v", summary, err)
	}
}
