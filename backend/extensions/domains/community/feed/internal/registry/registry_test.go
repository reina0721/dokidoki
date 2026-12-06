package registry

import (
	"context"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

func TestSourcesRegistrationSealAndLookup(t *testing.T) {
	s := NewSources()
	noop := func(context.Context, content.FeedQuery) ([]content.FeedItem, bool, error) {
		return nil, false, nil
	}
	if err := s.AddFeedSource(content.FeedSource{Kind: "posts", ListFeed: noop}); err != nil {
		t.Fatalf("add posts: %v", err)
	}
	if err := s.AddFeedSource(content.FeedSource{Kind: "article", ListFeed: noop}); err != nil {
		t.Fatalf("add article: %v", err)
	}
	if err := s.AddFeedSource(content.FeedSource{Kind: "post", ListFeed: noop}); err == nil {
		t.Fatal("expected duplicate kind 'post' after 'posts' to fail")
	}
	if err := s.AddFeedSource(content.FeedSource{Kind: ""}); err == nil {
		t.Fatal("expected empty kind to fail")
	}

	reg := s.Seal()
	if err := s.AddFeedSource(content.FeedSource{Kind: "video", ListFeed: noop}); err == nil {
		t.Fatal("expected AddFeedSource after Seal to fail")
	}
	if !slices.Equal(reg.Kinds(), []string{"article", "post"}) {
		t.Fatalf("unexpected sorted kinds: %v", reg.Kinds())
	}
	if _, ok := reg.Get("posts"); !ok {
		t.Fatal("expected plural alias 'posts' lookup to resolve 'post'")
	}
	if _, ok := reg.Get("articles"); !ok {
		t.Fatal("expected plural alias 'articles' lookup to resolve 'article'")
	}
}
