package maintenance

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.systemupdate", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "system-update" {
		t.Fatalf("unexpected inspection descriptor: %+v", insp)
	}
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	present := map[string]bool{}
	uniqueEnforced := map[string]bool{}
	for _, f := range findings {
		if !f.Valid() || !strings.HasPrefix(f.ID, insp.ID+".") {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.present" {
			present[f.ID] = true
		}
		if f.Class == "data.unique-enforced" {
			uniqueEnforced[f.ID] = true
		}
	}
	for _, want := range []string{
		"system-update.config-key",
		"system-update.target-id",
		"system-update.operation-id",
		"system-update.operations-timeline",
	} {
		if !present[want] {
			t.Fatalf("expected index.present for %q, findings=%+v", want, findings)
		}
	}
	if !uniqueEnforced["system-update.config-key"] || !uniqueEnforced["system-update.target-id"] || !uniqueEnforced["system-update.operation-id"] {
		t.Fatalf("expected unique enforcement findings, got %+v", findings)
	}
}
