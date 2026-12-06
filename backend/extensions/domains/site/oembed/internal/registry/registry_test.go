package registry

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

func TestProvidersSealDuplicateAndResolve(t *testing.T) {
	p := NewProviders()
	spec := content.EmbedMetadataProvider{
		Kind: "video",
		Resolve: func(_ context.Context, ref string) (content.EmbedMetadata, bool, error) {
			return content.EmbedMetadata{Title: "Sample " + ref, CanonicalPath: "/videos/" + ref}, true, nil
		},
	}
	if p.Kind(spec) != "video" {
		t.Fatalf("unexpected identity: %q", p.Kind(spec))
	}
	if err := p.AddEmbedMetadataProvider(spec); err != nil {
		t.Fatalf("add failed: %v", err)
	}
	if err := p.AddEmbedMetadataProvider(spec); err == nil {
		t.Fatal("expected duplicate kind rejection")
	}

	reg := p.Seal()
	if err := p.AddEmbedMetadataProvider(content.EmbedMetadataProvider{
		Kind:    "article",
		Resolve: spec.Resolve,
	}); err == nil {
		t.Fatal("expected sealed receiver to reject late additions")
	}

	meta, ok, err := reg.Resolve(t.Context(), "VIDEO", "42")
	if err != nil || !ok || meta.Kind != "video" || meta.ID != "42" || meta.Title != "Sample 42" {
		t.Fatalf("unexpected resolved metadata: ok=%v err=%v meta=%+v", ok, err, meta)
	}
}
