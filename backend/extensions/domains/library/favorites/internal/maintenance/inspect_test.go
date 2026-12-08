package maintenance

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.favorites", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "favorites" {
		t.Fatalf("unexpected inspection: %+v", insp)
	}
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	present := map[string]bool{}
	for _, f := range findings {
		if !f.Valid() || !strings.HasPrefix(f.ID, insp.ID+".") {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.present" {
			present[f.ID] = true
		}
	}
	for _, p := range plans {
		if !present[p.id] {
			t.Fatalf("missing index.present for %q in %+v", p.id, findings)
		}
	}
}
