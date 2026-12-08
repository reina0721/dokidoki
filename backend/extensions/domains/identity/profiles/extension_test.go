package profiles

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
)

type setupSink struct{ item datastore.SchemaSpec }

func (s *setupSink) AddSchema(p datastore.SchemaSpec) error { s.item = p; return nil }

type workerSink struct {
	handlers  []jobs.HandlerSpec
	schedules []jobs.ScheduleSpec
}

func (w *workerSink) AddHandler(h jobs.HandlerSpec) error   { w.handlers = append(w.handlers, h); return nil }
func (w *workerSink) AddSchedule(s jobs.ScheduleSpec) error { w.schedules = append(w.schedules, s); return nil }

type exportSink struct{ sources []content.ExportSource }

func (e *exportSink) AddExportSource(s content.ExportSource) error {
	e.sources = append(e.sources, s)
	return nil
}

type cleanupSink struct{ hooks []content.CleanupHook }

func (c *cleanupSink) AddCleanupHook(h content.CleanupHook) error {
	c.hooks = append(c.hooks, h)
	return nil
}

func TestProfilesSetupOrder(t *testing.T) {
	var s setupSink
	if err := RegisterSetups(SetupInputs{Schemas: &s}); err != nil || s.item.ID != "profiles" || s.item.Order != 20 || s.item.Suborder != 1 {
		t.Fatalf("unexpected profiles setup: %+v err=%v", s.item, err)
	}
}

func TestProfilesWorkerExportAndCleanupRegistrations(t *testing.T) {
	ws := &workerSink{}
	if err := RegisterWorker(WorkerInputs{Handlers: ws, Schedules: ws}); err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}
	if len(ws.handlers) != 2 || ws.handlers[0].ID != "profiles.verify-extlink" || ws.handlers[0].Kind != "profiles.verify_extlink" ||
		ws.handlers[1].ID != "profiles.expire-moods" || ws.handlers[1].Kind != "profiles.expire_moods" {
		t.Fatalf("unexpected handlers: %+v", ws.handlers)
	}
	if len(ws.schedules) != 1 || ws.schedules[0].ID != "profiles.mood-sweep" {
		t.Fatalf("unexpected schedules: %+v", ws.schedules)
	}

	es := &exportSink{}
	if err := RegisterDataExport(ExportInputs{Out: es}); err != nil || len(es.sources) != 1 || es.sources[0].ID != "profiles" {
		t.Fatalf("unexpected dataexport registration: %+v err=%v", es.sources, err)
	}

	cs := &cleanupSink{}
	if err := RegisterCleanup(CleanupInputs{Out: cs}); err != nil || len(cs.hooks) != 1 || cs.hooks[0].ID != "profiles" {
		t.Fatalf("unexpected cleanup registration: %+v err=%v", cs.hooks, err)
	}
}

var _ func(RouteInputs) error = BindRoutes
