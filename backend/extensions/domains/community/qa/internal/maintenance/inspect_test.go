package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.qa", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "qa" {
		t.Fatalf("invalid inspection: %+v", insp)
	}
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seenBounty := false
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
		if f.ID == "qa.questions-bounty-expire" && f.Class == "query.candidate" && f.Count == 1 {
			seenBounty = true
		}
	}
	if !seenBounty {
		t.Fatalf("expected qa.questions-bounty-expire query.candidate finding, got %+v", findings)
	}
}
