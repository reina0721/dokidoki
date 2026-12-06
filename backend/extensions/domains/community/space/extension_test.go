package space

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

func TestBindLookupProvidesWorkLookupAndProviderRegistry(t *testing.T) {
	p := NewProviders()
	if err := p.AddSpaceProvider(content.SpaceProvider{
		Kind: "article",
		ResolveWorks: func(_ context.Context, _ string, ids []string) (map[string]content.WorkSummary, error) {
			return map[string]content.WorkSummary{
				"art-1": {Kind: "article", ID: "art-1", Title: "Architecture Guide", AuthorAccountID: "acct-1"},
			}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	out, err := BindLookup(LookupInputs{Providers: p})
	if err != nil {
		t.Fatalf("BindLookup: %v", err)
	}
	if out.Lookup == nil || out.Providers == nil {
		t.Fatal("expected non-nil Lookup and Providers outputs")
	}
	summary, found, err := out.Lookup.ResolveWork(context.Background(), "viewer", "article", "art-1")
	if err != nil || !found || summary.Title != "Architecture Guide" {
		t.Fatalf("ResolveWork failed: summary=%+v found=%v err=%v", summary, found, err)
	}
}
