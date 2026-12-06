package danmaku

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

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

type dummyStore struct{ api.Store }

func TestRegisterSchemaAndWorkerContributions(t *testing.T) {
	var ss schemaSink
	if err := RegisterSchema(SchemaInputs{Schemas: &ss}); err != nil {
		t.Fatalf("RegisterSchema failed: %v", err)
	}
	if len(ss.items) != 1 || ss.items[0].Namespace != "danmaku" || len(ss.items[0].Fields) == 0 {
		t.Fatalf("unexpected schema registration: %+v", ss.items)
	}

	var hs handlerSink
	if err := RegisterWorker(WorkerInputs{Store: dummyStore{}, Handlers: &hs}); err != nil {
		t.Fatalf("RegisterWorker failed: %v", err)
	}
	if len(hs.items) != 1 || hs.items[0].Kind != api.JobKindGenerateMask {
		t.Fatalf("unexpected worker registration: %+v", hs.items)
	}
}
