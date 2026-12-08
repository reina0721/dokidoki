package maintenance

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionWithEnsuredSchemaReportsPresentIndexes(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.assets", store.Schema())
	insp := Inspection(ds)
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	present := 0
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if !strings.HasPrefix(f.ID, insp.ID+".") {
			t.Fatalf("finding ID %q does not start with %q.", f.ID, insp.ID)
		}
		if f.Class == "index.missing" {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
		if f.Class == "index.present" {
			present++
		}
	}
	if present != len(plans) {
		t.Fatalf("expected %d index.present findings, got %d", len(plans), present)
	}
}

func TestInspectionWithoutSchemaReportsMissingIndexes(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.assets")
	insp := Inspection(ds)
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	missing := 0
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing" {
			missing++
		}
	}
	if missing != len(plans) {
		t.Fatalf("expected %d index.missing findings, got %d", len(plans), missing)
	}
}
