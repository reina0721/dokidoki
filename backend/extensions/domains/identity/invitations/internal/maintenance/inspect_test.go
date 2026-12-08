package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.invitations", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "invitations" {
		t.Fatalf("invalid inspection: %+v", insp)
	}
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seenUnique := false
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
		if f.ID == "invitations.code" && f.Class == "constraint.full-unique" && f.Count == 1 {
			seenUnique = true
		}
	}
	if !seenUnique {
		t.Fatalf("expected invitations.code constraint.full-unique finding, got %+v", findings)
	}
}
