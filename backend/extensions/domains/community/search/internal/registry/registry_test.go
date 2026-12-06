package registry_test

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/registry"
)

func TestSourcesRegistrationSealAndFiltering(t *testing.T) {
	s := registry.NewSources()
	if err := s.AddSearchSource(content.SearchSource{Kind: "Video"}); err != nil {
		t.Fatalf("add video: %v", err)
	}
	if err := s.AddSearchSource(content.SearchSource{Kind: "article"}); err != nil {
		t.Fatalf("add article: %v", err)
	}
	if err := s.AddSearchSource(content.SearchSource{Kind: "video"}); err == nil {
		t.Fatalf("expected duplicate kind rejection")
	}
	if err := s.AddSearchSource(content.SearchSource{Kind: ""}); err == nil {
		t.Fatalf("expected empty kind rejection")
	}

	reg := s.Seal()
	if err := s.AddSearchSource(content.SearchSource{Kind: "moment"}); err == nil {
		t.Fatalf("expected post-seal rejection")
	}
	if !slices.Equal(reg.Kinds(), []string{"article", "video"}) {
		t.Fatalf("kinds = %v, want [article video]", reg.Kinds())
	}
	if _, ok := reg.Get("VIDEO"); !ok {
		t.Fatalf("expected case-insensitive lookup for video")
	}
	if got := reg.ForKinds([]string{"video", "unknown"}); len(got) != 1 || got[0].Kind != "video" {
		t.Fatalf("ForKinds = %+v", got)
	}
	if got := reg.ForKinds(nil); len(got) != 2 {
		t.Fatalf("ForKinds(nil) len = %d, want 2", len(got))
	}
}
