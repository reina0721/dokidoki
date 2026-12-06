package store

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
)

func TestBookmarkKindDerivationAndTagNormalization(t *testing.T) {
	ts := 42.5
	if got := deriveKind(&ts, "", ""); got != api.KindTimestamp {
		t.Fatalf("expected timestamp kind, got %q", got)
	}
	if got := deriveKind(nil, "p-1", "quoted text"); got != api.KindHighlight {
		t.Fatalf("expected highlight kind, got %q", got)
	}
	b := toAPIBookmark(bookmarkDoc{
		BookmarkID: "bm-1",
		AccountID:  "acct-1",
		TargetType: api.TargetArticle,
		TargetID:   "art-1",
		QuoteText:  "excerpt",
	})
	if b.Kind != api.KindHighlight || b.Tags == nil || len(b.Tags) != 0 {
		t.Fatalf("unexpected bookmark projection: %+v", b)
	}
}
