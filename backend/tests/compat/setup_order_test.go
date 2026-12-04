package compat_test

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
	"slices"
	"testing"
)

// Compare actual completed setup callbacks, including the three participants at order 20.
func verifySetupOrder(t *testing.T, executed []state.Setup) {
	t.Helper()
	want := []state.Setup{
		{Owner: "domains.rbac.adapter.mongo.setup", ID: "rbac", Order: 10, Suborder: 0},
		{Owner: "domains.accounts.adapter.mongo.setup", ID: "accounts", Order: 20, Suborder: 0},
		{Owner: "domains.profiles.adapter.mongo.setup", ID: "profiles", Order: 20, Suborder: 1},
		{Owner: "domains.invitations.adapter.mongo.setup", ID: "invitations", Order: 20, Suborder: 2},
		{Owner: "domains.accounts.adapter.mongo.read-exports", ID: "accounts.read-exports", Order: 21, Suborder: 0},
		{Owner: "domains.profiles.adapter.mongo.read-exports", ID: "profiles.read-exports", Order: 21, Suborder: 1},
		{Owner: "domains.invitations.adapter.mongo.read-exports", ID: "invitations-profile-links", Order: 21, Suborder: 2},
		{Owner: "domains.profiles.adapter.mongo.community-setup", ID: "profiles.community-v1", Order: 22, Suborder: 0},
		{Owner: "domains.profiles.adapter.mongo.public-author-setup", ID: "profiles.public-author-v1", Order: 22, Suborder: 1},
		{Owner: "domains.profiles.adapter.mongo.video-setup", ID: "profiles.video-v1", Order: 22, Suborder: 2},
		{Owner: "domains.profiles.adapter.mongo.video-tag-setup", ID: "profiles.video-tag-v1", Order: 22, Suborder: 3},
		{Owner: "domains.verification.adapter.mongo.setup", ID: "factors", Order: 30, Suborder: 0},
		{Owner: "domains.blocking.adapter.mongo.setup", ID: "block", Order: 40, Suborder: 0},
		{Owner: "domains.blocking.adapter.mongo.incoming-setup", ID: "blocking-incoming-v1", Order: 40, Suborder: 1},
		{Owner: "domains.feedgroups.adapter.mongo.setup", ID: "feedgroups", Order: 41, Suborder: 0},
		{Owner: "domains.videos.adapter.mongo.setup", ID: "video-management", Order: 50, Suborder: 0},
		{Owner: "domains.tags.adapter.mongo.setup", ID: "video-tag", Order: 60, Suborder: 0},
		{Owner: "domains.videos.adapter.mongo.feed-setup", ID: "videos.feed-v1", Order: 61, Suborder: 0},
		{Owner: "domains.videos.adapter.mongo.history-setup", ID: "videos.history-v1", Order: 62, Suborder: 0},
		{Owner: "domains.votes.adapter.mongo.setup", ID: "video-vote", Order: 70, Suborder: 0},
		{Owner: "domains.history.adapter.mongo.setup", ID: "history", Order: 80, Suborder: 0},
		{Owner: "domains.comments.adapter.mongo.setup", ID: "video-comment", Order: 90, Suborder: 0},
		{Owner: "domains.favorites.adapter.mongo.setup", ID: "favorites", Order: 100, Suborder: 0},
	}
	if !slices.Equal(executed, want) {
		t.Fatalf("completed database setup order: %v, want %v", executed, want)
	}
}
