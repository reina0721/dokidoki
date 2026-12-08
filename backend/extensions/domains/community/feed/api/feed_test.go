package api_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
)

func TestNormalizeKindAndMergePrefixPhase4(t *testing.T) {
	cases := []struct {
		raw        string
		want       string
		wantOK     bool
		wantPrefix string
	}{
		// Existing kinds & aliases preserved 100% intact.
		{raw: "all", want: api.KindAll, wantOK: true, wantPrefix: "all:"},
		{raw: "video", want: api.KindVideo, wantOK: true, wantPrefix: "v:"},
		{raw: "videos", want: api.KindVideo, wantOK: true, wantPrefix: "v:"},
		{raw: "moment", want: api.KindMoment, wantOK: true, wantPrefix: "m:"},
		{raw: "moments", want: api.KindMoment, wantOK: true, wantPrefix: "m:"},
		{raw: "article", want: api.KindArticle, wantOK: true, wantPrefix: "article:"},
		{raw: "articles", want: api.KindArticle, wantOK: true, wantPrefix: "article:"},
		{raw: "post", want: api.KindPost, wantOK: true, wantPrefix: "post:"},
		{raw: "posts", want: api.KindPost, wantOK: true, wantPrefix: "post:"},
		{raw: "circle_post", want: api.KindPost, wantOK: true, wantPrefix: "post:"},
		{raw: "repost", want: api.KindRepost, wantOK: true, wantPrefix: "repost:"},
		{raw: "reposts", want: api.KindRepost, wantOK: true, wantPrefix: "repost:"},
		{raw: "live", want: api.KindLive, wantOK: true, wantPrefix: "live:"},
		{raw: "lives", want: api.KindLive, wantOK: true, wantPrefix: "live:"},
		{raw: "answer", want: api.KindAnswer, wantOK: true, wantPrefix: "answer:"},
		{raw: "answers", want: api.KindAnswer, wantOK: true, wantPrefix: "answer:"},

		// Phase 4 new kinds & aliases.
		{raw: "illustration", want: api.KindIllustration, wantOK: true, wantPrefix: "illustration:"},
		{raw: "illustrations", want: api.KindIllustration, wantOK: true, wantPrefix: "illustration:"},
		{raw: " ILLUSTRATIONS ", want: api.KindIllustration, wantOK: true, wantPrefix: "illustration:"},
		{raw: "manga", want: api.KindManga, wantOK: true, wantPrefix: "manga:"},
		{raw: "photo", want: api.KindPhoto, wantOK: true, wantPrefix: "photo:"},
		{raw: "photos", want: api.KindPhoto, wantOK: true, wantPrefix: "photo:"},
		{raw: "question", want: api.KindQuestion, wantOK: true, wantPrefix: "question:"},
		{raw: "questions", want: api.KindQuestion, wantOK: true, wantPrefix: "question:"},
		{raw: "entry", want: api.KindEntry, wantOK: true, wantPrefix: "entry:"},
		{raw: "entries", want: api.KindEntry, wantOK: true, wantPrefix: "entry:"},
		{raw: "wiki", want: api.KindEntry, wantOK: true, wantPrefix: "entry:"},

		// Invalid kinds rejected.
		{raw: "", want: "", wantOK: false},
		{raw: "unknown_kind", want: "", wantOK: false},
	}

	for _, tc := range cases {
		got, ok := api.NormalizeKind(tc.raw)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("NormalizeKind(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
			continue
		}
		if ok && tc.wantPrefix != "" {
			if p := api.MergePrefix(got); p != tc.wantPrefix {
				t.Errorf("MergePrefix(%q) = %q, want %q", got, p, tc.wantPrefix)
			}
		}
	}

	// Verify MergeID preserves video numeric padding & moment "m:" prefix alongside new kinds.
	if id := api.MergeID(content.FeedItem{Kind: "videos", ID: "42"}); id != "v:00000000000000000042" {
		t.Fatalf("unexpected video MergeID: %q", id)
	}
	if id := api.MergeID(content.FeedItem{Kind: "moments", ID: "mom-1"}); id != "m:mom-1" {
		t.Fatalf("unexpected moment MergeID: %q", id)
	}
	if id := api.MergeID(content.FeedItem{Kind: "illustrations", ID: "ill-9"}); id != "illustration:ill-9" {
		t.Fatalf("unexpected illustration MergeID: %q", id)
	}
	if id := api.MergeID(content.FeedItem{Kind: "wiki", ID: "ent-7"}); id != "entry:ent-7" {
		t.Fatalf("unexpected wiki/entry MergeID: %q", id)
	}
}
