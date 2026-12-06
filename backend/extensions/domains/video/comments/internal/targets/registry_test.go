package targets

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

func TestTargetsRegistryLifecycleAndResolution(t *testing.T) {
	rec := NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{TargetType: "", Resolve: func(context.Context, string, string, string) (content.ResolvedTarget, bool, error) {
		return content.ResolvedTarget{}, false, nil
	}}); err == nil {
		t.Fatal("expected error for empty target type")
	}
	if err := rec.AddTargetResolver(content.TargetResolver{TargetType: "moment", Resolve: nil}); err == nil {
		t.Fatal("expected error for nil Resolve function")
	}
	if id := rec.TargetType(content.TargetResolver{TargetType: "  Article "}); id != "article" {
		t.Fatalf("unexpected identity %q", id)
	}

	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "article",
		Resolve: func(_ context.Context, ref, viewer, token string) (content.ResolvedTarget, bool, error) {
			if ref == "art-1" {
				return content.ResolvedTarget{
					TargetID:       "art-uuid-1",
					OwnerAccountID: "author-1",
					Accessible:     true,
				}, true, nil
			}
			return content.ResolvedTarget{}, false, nil
		},
	}); err != nil {
		t.Fatalf("add article resolver: %v", err)
	}
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "ARTICLE",
		Resolve: func(context.Context, string, string, string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{}, false, nil
		},
	}); err == nil {
		t.Fatal("expected duplicate target type rejection")
	}
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "moment",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{TargetType: "moment", TargetID: ref, Accessible: true}, true, nil
		},
	}); err != nil {
		t.Fatalf("add moment resolver: %v", err)
	}

	reg := rec.Seal()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "podcast",
		Resolve: func(context.Context, string, string, string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{}, false, nil
		},
	}); err == nil {
		t.Fatal("expected post-seal registration rejection")
	}

	if !reg.Has("article") || !reg.Has("MOMENT") || reg.Has("video") {
		t.Fatalf("unexpected Has state: types=%v", reg.TargetTypes())
	}
	got, found, err := reg.Resolve(t.Context(), "article", "art-1", "viewer-1", "")
	if err != nil || !found || got.TargetType != "article" || got.TargetID != "art-uuid-1" || got.OwnerAccountID != "author-1" {
		t.Fatalf("unexpected resolve result: got=%+v found=%v err=%v", got, found, err)
	}
	if _, found, err := reg.Resolve(t.Context(), "article", "missing", "", ""); err != nil || found {
		t.Fatalf("expected not found, got found=%v err=%v", found, err)
	}
}
