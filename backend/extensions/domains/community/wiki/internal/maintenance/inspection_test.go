package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.wiki", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "wiki" {
		t.Fatalf("invalid inspection: %+v", insp)
	}
	findings, err := insp.Inspect(t.Context())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seenSlug := false
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
		if f.ID == "wiki.entries.slug" && f.Class == "constraint.full-unique" && f.Count == 1 {
			seenSlug = true
		}
	}
	if !seenSlug {
		t.Fatalf("expected wiki.entries.slug constraint.full-unique finding, got %+v", findings)
	}
}
