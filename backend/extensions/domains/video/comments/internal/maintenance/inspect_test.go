package maintenance

import (
	"context"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.comments", store.Schema())
	insp := Inspection(ds)
	if insp.ID != "comments" {
		t.Fatalf("unexpected inspection ID %q", insp.ID)
	}
	findings, err := insp.Inspect(context.Background())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	seen := make(map[string]bool, len(findings))
	for _, f := range findings {
		if !f.Valid() || !strings.HasPrefix(f.ID, insp.ID+".") {
			t.Fatalf("invalid finding %+v", f)
		}
		seen[f.ID+":"+f.Class] = true
	}
	for _, want := range []string{
		"comments.floor:index.present",
		"comments.floor:data.unique-enforced",
		"comments.target-floor:index.present",
		"comments.target-floor:data.unique-enforced",
		"comments.votes:index.present",
		"comments.votes:data.unique-enforced",
	} {
		if !seen[want] {
			t.Fatalf("expected finding %q, got %+v", want, findings)
		}
	}
}
