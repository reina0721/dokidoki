package registry

import (
	"context"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

func TestProvidersSealAndResolveWork(t *testing.T) {
	p := NewProviders()
	if p.ProviderID(content.SpaceProvider{Kind: " video "}) != "video" {
		t.Fatal("ProviderID did not trim kind")
	}
	if err := p.AddSpaceProvider(content.SpaceProvider{Kind: ""}); err == nil {
		t.Fatal("expected error for empty kind")
	}
	if err := p.AddSpaceProvider(content.SpaceProvider{
		Kind: "video",
		ResolveWorks: func(_ context.Context, viewer string, ids []string) (map[string]content.WorkSummary, error) {
			out := map[string]content.WorkSummary{}
			for _, id := range ids {
				if id == "v-1" && viewer != "blocked" {
					out[id] = content.WorkSummary{
						ID:              "v-1",
						Title:           "Intro Video",
						AuthorAccountID: "owner-1",
						AuthorUID:       7,
					}
				}
			}
			return out, nil
		},
	}); err != nil {
		t.Fatalf("add video provider: %v", err)
	}
	if err := p.AddSpaceProvider(content.SpaceProvider{Kind: "video"}); err == nil {
		t.Fatal("expected duplicate kind rejection")
	}
	if err := p.AddSpaceProvider(content.SpaceProvider{Kind: "article"}); err != nil {
		t.Fatalf("add article provider: %v", err)
	}

	reg := p.Seal()
	if err := p.AddSpaceProvider(content.SpaceProvider{Kind: "moment"}); err == nil {
		t.Fatal("expected sealed receiver to reject further additions")
	}
	if !slices.Equal(reg.Kinds(), []string{"article", "video"}) {
		t.Fatalf("expected sorted kinds [article video], got %v", reg.Kinds())
	}

	got, found, err := reg.ResolveWork(context.Background(), "viewer-1", "video", "v-1")
	if err != nil || !found || got.Kind != "video" || got.Title != "Intro Video" {
		t.Fatalf("unexpected ResolveWork result: got=%+v found=%v err=%v", got, found, err)
	}
	_, found, err = reg.ResolveWork(context.Background(), "blocked", "video", "v-1")
	if err != nil || found {
		t.Fatalf("expected inaccessible work to return found=false, got found=%v err=%v", found, err)
	}
	_, found, err = reg.ResolveWork(context.Background(), "viewer-1", "unknown", "v-1")
	if err != nil || found {
		t.Fatalf("expected unknown kind to return found=false, got found=%v err=%v", found, err)
	}
}
