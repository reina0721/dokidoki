package maintenance

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.votes", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "votes" {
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
	for _, want := range []string{"votes.identity", "votes.tally"} {
		if !present[want] {
			t.Fatalf("expected index.present for %q, findings=%+v", want, findings)
		}
	}
	if !uniqueEnforced["votes.identity"] {
		t.Fatalf("expected unique enforcement for votes.identity, findings=%+v", findings)
	}
}
