package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.blocking", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "blocking" {
		t.Fatalf("invalid inspection: %+v", insp)
	}
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seenCreated := false
	seenRuleUnique := false
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
		if f.ID == "blocking.created" && f.Class == "query.candidate" && f.Count == 1 {
			seenCreated = true
		}
		if f.ID == "blocking.rule" && f.Class == "constraint.full-unique" && f.Count == 1 {
			seenRuleUnique = true
		}
	}
	if !seenCreated || !seenRuleUnique {
		t.Fatalf("missing expected findings: created=%v ruleUnique=%v findings=%+v", seenCreated, seenRuleUnique, findings)
	}
}
