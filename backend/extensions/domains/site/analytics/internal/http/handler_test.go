package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/locales"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type routeTable struct{ routes map[string]transport.Route }

func (r *routeTable) AddRoute(rt transport.Route) error {
	if r.routes == nil {
		r.routes = map[string]transport.Route{}
	}
	r.routes[rt.ID] = rt
	return nil
}

type permGuard struct {
	principal access.Principal
	perms     map[string]int
}

func (g *permGuard) RequirePermission(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	if g.perms == nil {
		g.perms = map[string]int{}
	}
	g.perms[perm]++
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, g.principal)
	}
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	env := transport.Envelope[any]{Data: data}
	if len(meta) > 0 {
		env.Meta = meta[0]
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(env)
}

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	env := transport.Envelope[any]{Data: data}
	if len(meta) > 0 {
		env.Meta = meta[0]
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(env)
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", "5")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Params: spec.Params},
	})
}

func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
			Error: transport.ErrorBody{Code: "http.invalid_json", Message: "invalid json"},
		})
		return false
	}
	return true
}

type fakeStore struct {
	daily    map[string]api.DailySnapshot
	cohorts  map[string]api.CohortSnapshot
	recorded []api.Event
}

func (s *fakeStore) RecordEvent(_ context.Context, ev api.Event) error {
	s.recorded = append(s.recorded, ev)
	return nil
}

func (s *fakeStore) RecordBatch(_ context.Context, events []api.Event) (int, error) {
	s.recorded = append(s.recorded, events...)
	return len(events), nil
}

func (s *fakeStore) RecordActiveActor(context.Context, string, string, bool, bool) error { return nil }
func (s *fakeStore) AggregateDayEvents(context.Context, string, int64) (api.DayEventAggregate, error) {
	return api.DayEventAggregate{}, nil
}
func (s *fakeStore) CountActiveActors(context.Context, string, string) (int64, error) { return 0, nil }
func (s *fakeStore) CountActiveCreators(context.Context, string) (int64, error)       { return 0, nil }
func (s *fakeStore) CountNewUsers(context.Context, string) (int64, error)             { return 0, nil }
func (s *fakeStore) ComputeCohortRetention(context.Context, string, string, string, string) (int64, int64, int64, int64, error) {
	return 0, 0, 0, 0, nil
}
func (s *fakeStore) SaveDailySnapshot(_ context.Context, snap api.DailySnapshot) error {
	s.daily[snap.DayKey] = snap
	return nil
}
func (s *fakeStore) ListDailySnapshots(_ context.Context, fromDay, toDay string) ([]api.DailySnapshot, error) {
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
func (s *fakeStore) SaveCohortSnapshot(_ context.Context, snap api.CohortSnapshot) error {
	s.cohorts[snap.CohortDay] = snap
	return nil
}
func (s *fakeStore) ListCohortSnapshots(_ context.Context, fromDay, toDay string) ([]api.CohortSnapshot, error) {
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

type fakeRollup struct {
	err error
}

func (f fakeRollup) RollupDay(_ context.Context, dayKey string) (api.DailyRollupSummary, error) {
	if f.err != nil {
		return api.DailyRollupSummary{}, f.err
	}
	return api.DailyRollupSummary{
		Daily: api.DailySnapshot{DayKey: dayKey, DAU: 100, MAU: 400},
		Cohorts: []api.CohortSnapshot{
			{CohortDay: dayKey, CohortSize: 20, D1Retained: 10, D1Rate: 0.5},
		},
	}, nil
}

func (f fakeRollup) RollupRange(_ context.Context, fromDay, toDay string) (api.RangeRollupSummary, error) {
	if f.err != nil {
		return api.RangeRollupSummary{}, f.err
	}
	return api.RangeRollupSummary{
		FromDay:        fromDay,
		ToDay:          toDay,
		DaysComputed:   2,
		CohortsUpdated: 1,
		Daily:          []api.DailySnapshot{{DayKey: fromDay, DAU: 50, MAU: 200}, {DayKey: toDay, DAU: 80, MAU: 250}},
		Cohorts:        []api.CohortSnapshot{{CohortDay: fromDay, CohortSize: 10}},
	}, nil
}

type auditSpy struct{ events []audit.Event }

func (a *auditSpy) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

type denyAdmission struct{}

func (denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyAdmission) AllowOrigin(context.Context, admission.Class) bool { return true }

func TestLocaleCatalogParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil {
		t.Fatalf("locale catalog validation failed: %v", err)
	}
	if len(keys) != 7 {
		t.Fatalf("expected 7 locale keys, got %d: %v", len(keys), keys)
	}
}

func TestAllAnalyticsEndpointsAndSelfAudit(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	st := &fakeStore{
		daily: map[string]api.DailySnapshot{
			"2026-12-03": {
				DayKey: "2026-12-03", DAU: 80, MAU: 400, NewUsers: 10, Interactions: 100,
			},
			"2026-12-04": {
				DayKey: "2026-12-04", DAU: 90, MAU: 450, NewUsers: 15, Interactions: 120,
			},
			"2026-12-05": {
				DayKey: "2026-12-05", DAU: 100, MAU: 500, NewUsers: 20, ActiveCreators: 12,
				ContentCreated: map[string]int64{"video": 5, "article": 3}, ContentCreatedTotal: 8,
				ContentConsumed: api.ContentConsumedBreakdown{Views: 300, Plays: 200, Reads: 50, Total: 550},
				Interactions: 200, ModerationBacklog: 15, ModerationResolved: 10, ModerationAvgSLASeconds: 600, ModerationBreachedSLA: 1,
				RevenueGrossCents: 5000, CoinIssued: 1000, CoinSpent: 750,
			},
			"2026-12-06": {
				DayKey: "2026-12-06", DAU: 150, MAU: 600, NewUsers: 30, ActiveCreators: 18,
				ContentCreated: map[string]int64{"video": 7}, ContentCreatedTotal: 7,
				ContentConsumed: api.ContentConsumedBreakdown{Views: 400, Plays: 300, Reads: 100, Total: 800},
				Interactions: 300, ModerationBacklog: 9, ModerationResolved: 20, ModerationAvgSLASeconds: 900, ModerationBreachedSLA: 2,
				RevenueGrossCents: 10000, CoinIssued: 2000, CoinSpent: 1500,
			},
		},
		cohorts: map[string]api.CohortSnapshot{
			"2026-12-05": {CohortDay: "2026-12-05", CohortSize: 100, D1Retained: 40, D7Retained: 20, D30Retained: 10, D1Rate: 0.4, D7Rate: 0.2, D30Rate: 0.1},
			"2026-12-06": {CohortDay: "2026-12-06", CohortSize: 100, D1Retained: 60, D7Retained: 30, D30Retained: 20, D1Rate: 0.6, D7Rate: 0.3, D30Rate: 0.2},
		},
	}
	guard := &permGuard{principal: access.Principal{AccountID: "bi-admin-1"}}
	aud := &auditSpy{}
	rt := &routeTable{}
	if err := (Handlers{
		Store:     st,
		Rollup:    fakeRollup{},
		Guard:     guard,
		Responder: testResponder{},
		Audit:     aud,
		Clock:     fixedClock{now: now},
	}).Register(rt); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if guard.perms[PermBIRead] != 5 || guard.perms[PermBIManage] != 2 {
		t.Fatalf("unexpected permission bindings: %+v", guard.perms)
	}

	// 1. Overview
	ovRec := httptest.NewRecorder()
	rt.routes["GET /api/v1/admin/bi/overview"].Handle.ServeHTTP(ovRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/overview?from=2026-12-05&to=2026-12-06", nil))
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overview failed: %d %s", ovRec.Code, ovRec.Body.String())
	}
	var ovEnv struct{ Data overviewPayload `json:"data"` }
	_ = json.Unmarshal(ovRec.Body.Bytes(), &ovEnv)
	if ovEnv.Data.Latest.DAU != 150 || ovEnv.Data.Latest.Stickiness != 0.25 || ovEnv.Data.Deltas.NewUsers.Previous != 25 || ovEnv.Data.Deltas.NewUsers.Current != 50 {
		t.Fatalf("unexpected overview payload: %+v", ovEnv.Data)
	}

	// 2. Retention
	retRec := httptest.NewRecorder()
	rt.routes["GET /api/v1/admin/bi/retention"].Handle.ServeHTTP(retRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/retention?from=2026-12-05&to=2026-12-06", nil))
	if retRec.Code != http.StatusOK {
		t.Fatalf("retention failed: %d %s", retRec.Code, retRec.Body.String())
	}
	var retEnv struct{ Data retentionPayload `json:"data"` }
	_ = json.Unmarshal(retRec.Body.Bytes(), &retEnv)
	if retEnv.Data.WeightedAverage.TotalCohortSize != 200 || retEnv.Data.WeightedAverage.D1Rate != 0.5 {
		t.Fatalf("unexpected retention payload: %+v", retEnv.Data)
	}

	// 3. Content Flow
	cfRec := httptest.NewRecorder()
	rt.routes["GET /api/v1/admin/bi/content-flow"].Handle.ServeHTTP(cfRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/content-flow?from=2026-12-05&to=2026-12-06", nil))
	if cfRec.Code != http.StatusOK {
		t.Fatalf("content-flow failed: %d %s", cfRec.Code, cfRec.Body.String())
	}
	var cfEnv struct{ Data contentFlowPayload `json:"data"` }
	_ = json.Unmarshal(cfRec.Body.Bytes(), &cfEnv)
	if cfEnv.Data.Totals.CreatedByGenre["video"] != 12 || cfEnv.Data.Totals.ConsumedTotal != 1350 || cfEnv.Data.Totals.AvgDailyActiveCreators != 15 {
		t.Fatalf("unexpected content-flow payload: %+v", cfEnv.Data)
	}

	// 4. Moderation SLA
	modRec := httptest.NewRecorder()
	rt.routes["GET /api/v1/admin/bi/moderation-sla"].Handle.ServeHTTP(modRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/moderation-sla?from=2026-12-05&to=2026-12-06", nil))
	if modRec.Code != http.StatusOK {
		t.Fatalf("moderation-sla failed: %d %s", modRec.Code, modRec.Body.String())
	}
	var modEnv struct{ Data moderationSLAPayload `json:"data"` }
	_ = json.Unmarshal(modRec.Body.Bytes(), &modEnv)
	if modEnv.Data.Summary.LatestBacklog != 9 || modEnv.Data.Summary.TotalResolved != 30 || modEnv.Data.Summary.BreachRate != 0.1 || modEnv.Data.Summary.AvgSLASeconds != 800 {
		t.Fatalf("unexpected moderation-sla payload: %+v", modEnv.Data)
	}

	// 5. Revenue
	revRec := httptest.NewRecorder()
	rt.routes["GET /api/v1/admin/bi/revenue"].Handle.ServeHTTP(revRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/revenue?from=2026-12-05&to=2026-12-06", nil))
	if revRec.Code != http.StatusOK {
		t.Fatalf("revenue failed: %d %s", revRec.Code, revRec.Body.String())
	}
	var revEnv struct{ Data revenuePayload `json:"data"` }
	_ = json.Unmarshal(revRec.Body.Bytes(), &revEnv)
	if revEnv.Data.Summary.GrossCents != 15000 || revEnv.Data.Summary.NetCoinDelta != 750 || revEnv.Data.Summary.CoinVelocity != 0.75 {
		t.Fatalf("unexpected revenue payload: %+v", revEnv.Data)
	}

	// 6. Batch Event Ingest (hashes actorId so raw PII never enters store)
	evBody := bytes.NewBufferString(`{"events":[{"category":"activity","metric":"active","actorId":"raw-user-99","isNewUser":true,"value":1}]}`)
	evRec := httptest.NewRecorder()
	rt.routes["POST /api/v1/admin/bi/events"].Handle.ServeHTTP(evRec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/bi/events", evBody))
	if evRec.Code != http.StatusCreated || len(st.recorded) != 1 || st.recorded[0].ActorHash == "raw-user-99" || !api.IsHashedActor(st.recorded[0].ActorHash) {
		t.Fatalf("unexpected ingest result: code=%d recorded=%+v", evRec.Code, st.recorded)
	}

	// 7. Manual Rollup Trigger + Self-Audit
	ruBody := bytes.NewBufferString(`{"dayKey":"2026-12-06"}`)
	ruRec := httptest.NewRecorder()
	rt.routes["POST /api/v1/admin/bi/rollup"].Handle.ServeHTTP(ruRec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/bi/rollup", ruBody))
	if ruRec.Code != http.StatusOK {
		t.Fatalf("rollup trigger failed: %d %s", ruRec.Code, ruRec.Body.String())
	}
	if len(aud.events) != 1 || aud.events[0].Action.String() != "analytics.bi.rollup" || aud.events[0].Outcome != audit.Succeeded {
		t.Fatalf("expected analytics.bi.rollup audit event, got %+v", aud.events)
	}

	// Invalid date range & oversized range errors.
	badRec := httptest.NewRecorder()
	rt.routes["GET /api/v1/admin/bi/overview"].Handle.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/overview?from=2026-12-08&to=2026-12-06", nil))
	if badRec.Code != http.StatusUnprocessableEntity || !strings.Contains(badRec.Body.String(), "analytics.invalid_date_range") {
		t.Fatalf("expected 422 analytics.invalid_date_range, got %d %s", badRec.Code, badRec.Body.String())
	}
	bigRec := httptest.NewRecorder()
	rt.routes["GET /api/v1/admin/bi/overview"].Handle.ServeHTTP(bigRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/overview?from=2025-01-01&to=2026-12-06", nil))
	if bigRec.Code != http.StatusUnprocessableEntity || !strings.Contains(bigRec.Body.String(), "analytics.range_too_large") {
		t.Fatalf("expected 422 analytics.range_too_large, got %d %s", bigRec.Code, bigRec.Body.String())
	}

	// Disabled rollup returns 409 analytics.disabled; rate limited returns 429 analytics.rate_limited.
	rtDisabled := &routeTable{}
	_ = Handlers{Store: st, Rollup: fakeRollup{err: api.ErrDisabled}, Guard: guard, Responder: testResponder{}, Clock: fixedClock{now: now}}.Register(rtDisabled)
	disRec := httptest.NewRecorder()
	rtDisabled.routes["POST /api/v1/admin/bi/rollup"].Handle.ServeHTTP(disRec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/bi/rollup", bytes.NewBufferString(`{"dayKey":"2026-12-06"}`)))
	if disRec.Code != http.StatusConflict || !strings.Contains(disRec.Body.String(), "analytics.disabled") {
		t.Fatalf("expected 409 analytics.disabled, got %d %s", disRec.Code, disRec.Body.String())
	}

	rtRL := &routeTable{}
	_ = Handlers{Store: st, Rollup: fakeRollup{}, Guard: guard, Responder: testResponder{}, Admission: denyAdmission{}}.Register(rtRL)
	rlRec := httptest.NewRecorder()
	rtRL.routes["GET /api/v1/admin/bi/overview"].Handle.ServeHTTP(rlRec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/bi/overview", nil))
	if rlRec.Code != http.StatusTooManyRequests || !strings.Contains(rlRec.Body.String(), "analytics.rate_limited") {
		t.Fatalf("expected 429 analytics.rate_limited, got %d %s", rlRec.Code, rlRec.Body.String())
	}
}
