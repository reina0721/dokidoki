package api_test

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
)

func TestAllKindsAndNormalizeKind(t *testing.T) {
	wantKinds := []string{
		api.KindVideo,
		api.KindMoment,
		api.KindArticle,
		api.KindQA,
		api.KindPost,
		api.KindUser,
		api.KindFavorite,
		api.KindLive,
		api.KindEntry,
		api.KindTopic,
		api.KindSubtitle,
		api.KindIllustration,
		api.KindManga,
		api.KindPhoto,
		api.KindPoll,
		api.KindDebate,
		api.KindForm,
		api.KindTag,
	}
	gotKinds := api.AllKinds()
	if !slices.Equal(gotKinds, wantKinds) {
		t.Fatalf("AllKinds() = %v, want %v", gotKinds, wantKinds)
	}

	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"", api.KindAll, true},
		{"all", api.KindAll, true},
		{"VIDEO", api.KindVideo, true},
		{"videos", api.KindVideo, true},
		{"moments", api.KindMoment, true},
		{"articles", api.KindArticle, true},
		{"qa", api.KindQA, true},
		{"posts", api.KindPost, true},
		{"circle_post", api.KindPost, true},
		{"users", api.KindUser, true},
		{"favorites", api.KindFavorite, true},
		{"collection", api.KindFavorite, true},
		{"live", api.KindLive, true},
		{"entries", api.KindEntry, true},
		{"wiki", api.KindEntry, true},
		{"topics", api.KindTopic, true},
		{"subtitles", api.KindSubtitle, true},
		{"illustration", api.KindIllustration, true},
		{"illustrations", api.KindIllustration, true},
		{"manga", api.KindManga, true},
		{"photo", api.KindPhoto, true},
		{"photos", api.KindPhoto, true},
		{"poll", api.KindPoll, true},
		{"polls", api.KindPoll, true},
		{"debate", api.KindDebate, true},
		{"debates", api.KindDebate, true},
		{"form", api.KindForm, true},
		{"forms", api.KindForm, true},
		{"tag", api.KindTag, true},
		{"tags", api.KindTag, true},
		{"unknown_kind", "", false},
	}
	for _, tc := range cases {
		got, ok := api.NormalizeKind(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeKind(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}
