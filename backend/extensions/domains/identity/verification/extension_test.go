package verification

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type unitSink struct{ unit host.Unit }

func (s *unitSink) Add(u host.Unit) error { s.unit = u; return nil }
func TestTemplateUnitChecksEachInstance(t *testing.T) {
	sink := &unitSink{}
	first, err := RegisterTemplates(sink)
	if err != nil || sink.unit.ID != "domains.verification.templates" {
		t.Fatal(err)
	}
	if err := sink.unit.Init(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	second, err := RegisterTemplates(sink)
	if err != nil || first.library == second.library {
		t.Fatal("shared template instance", err)
	}
}
