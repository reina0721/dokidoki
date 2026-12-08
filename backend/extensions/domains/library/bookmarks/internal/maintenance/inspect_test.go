package maintenance

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.bookmarks", store.Schema())
	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "bookmarks" {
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
	for _, want := range []string{"bookmarks.id", "bookmarks.recent", "bookmarks.target", "bookmarks.tags"} {
		if !present[want] {
			t.Fatalf("missing index.present for %q in %+v", want, findings)
		}
	}
}
