package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.visualworks", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "visualworks" {
		t.Fatalf("invalid inspection: %+v", insp)
	}
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seenWorkID := false
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
		if f.ID == "visualworks.work_id" && f.Class == "constraint.full-unique" && f.Count == 1 {
			seenWorkID = true
		}
	}
	if !seenWorkID {
		t.Fatalf("expected visualworks.work_id constraint.full-unique finding, got %+v", findings)
	}
}
