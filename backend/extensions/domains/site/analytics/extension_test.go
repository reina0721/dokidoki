package analytics

import (
	"context"
	"net/http"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

type setupSink struct{ items []datastore.SchemaSpec }

func (s *setupSink) AddSchema(p datastore.SchemaSpec) error {
	s.items = append(s.items, p)
	return nil
}

type schemaSink struct{ items []runtimecfg.SchemaSpec }

func (s *schemaSink) AddSchema(spec runtimecfg.SchemaSpec) error {
	s.items = append(s.items, spec)
	return nil
}

type handlerSink struct{ items []jobs.HandlerSpec }

func (h *handlerSink) AddHandler(spec jobs.HandlerSpec) error {
	h.items = append(h.items, spec)
	return nil
}

type scheduleSink struct{ items []jobs.ScheduleSpec }

func (s *scheduleSink) AddSchedule(spec jobs.ScheduleSpec) error {
	s.items = append(s.items, spec)
	return nil
}

type routeSink struct{ ids []string }

func (r *routeSink) AddRoute(rt transport.Route) error {
	r.ids = append(r.ids, rt.ID)
	return nil
}

type noopGuard struct{}

func (noopGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, access.Principal{}) }
}

type noopResponder struct{}

func (noopResponder) OK(http.ResponseWriter, *http.Request, any, ...*transport.Meta)      {}
func (noopResponder) Created(http.ResponseWriter, *http.Request, any, ...*transport.Meta) {}
func (noopResponder) NoContent(http.ResponseWriter, *http.Request)                        {}
func (noopResponder) Error(http.ResponseWriter, *http.Request, transport.ErrorSpec)       {}
func (noopResponder) Decode(http.ResponseWriter, *http.Request, any) bool                 { return true }

type stubStore struct{}

func (stubStore) RecordEvent(context.Context, api.Event) error           { return nil }
func (stubStore) RecordBatch(context.Context, []api.Event) (int, error)  { return 0, nil }
func (stubStore) RecordActiveActor(context.Context, string, string, bool, bool) error {
	return nil
}
func (stubStore) AggregateDayEvents(context.Context, string, int64) (api.DayEventAggregate, error) {
	return api.DayEventAggregate{}, nil
}
func (stubStore) CountActiveActors(context.Context, string, string) (int64, error) { return 0, nil }
func (stubStore) CountActiveCreators(context.Context, string) (int64, error)       { return 0, nil }
func (stubStore) CountNewUsers(context.Context, string) (int64, error)             { return 0, nil }
func (stubStore) ComputeCohortRetention(context.Context, string, string, string, string) (int64, int64, int64, int64, error) {
	return 0, 0, 0, 0, nil
}
func (stubStore) SaveDailySnapshot(context.Context, api.DailySnapshot) error { return nil }
func (stubStore) ListDailySnapshots(context.Context, string, string) ([]api.DailySnapshot, error) {
	return nil, nil
}
func (stubStore) SaveCohortSnapshot(context.Context, api.CohortSnapshot) error { return nil }
func (stubStore) ListCohortSnapshots(context.Context, string, string) ([]api.CohortSnapshot, error) {
	return nil, nil
}

func TestRegisterAllAnalyticsUnits(t *testing.T) {
	setups := &setupSink{}
	if err := RegisterSetup(SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "analytics" {
		t.Fatalf("RegisterSetup failed: items=%+v err=%v", setups.items, err)
	}

	schemas := &schemaSink{}
	if err := RegisterSchema(SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "analytics" {
		t.Fatalf("RegisterSchema failed: items=%+v err=%v", schemas.items, err)
	}

	cols := NewCollectors()
	if err := cols.AddCollector(api.CollectorSpec{
		Name: "moderation",
		Collect: func(context.Context, string) (map[string]int64, error) {
			return map[string]int64{"moderation.backlog": 5}, nil
		},
	}); err != nil {
		t.Fatalf("AddCollector failed: %v", err)
	}

	handlers := &handlerSink{}
	schedules := &scheduleSink{}
	wOut, err := RegisterWorker(WorkerInputs{
		Collectors: cols,
		Store:      stubStore{},
		Handlers:   handlers,
		Schedules:  schedules,
	})
	if err != nil || wOut.Rollup == nil || len(handlers.items) != 1 || len(schedules.items) != 1 {
		t.Fatalf("RegisterWorker failed: out=%+v handlers=%d schedules=%d err=%v", wOut, len(handlers.items), len(schedules.items), err)
	}

	routes := &routeSink{}
	if err := RegisterHTTP(HTTPInputs{
		Store:     stubStore{},
		Rollup:    wOut.Rollup,
		Guard:     noopGuard{},
		Responder: noopResponder{},
		Routes:    routes,
	}); err != nil || len(routes.ids) != 7 {
		t.Fatalf("RegisterHTTP failed: routes=%v err=%v", routes.ids, err)
	}
}
