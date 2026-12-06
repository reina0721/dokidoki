package visibility

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
)

type stubFollowing map[[2]string]bool

func (s stubFollowing) IsFollowing(_ context.Context, follower, target string) (bool, error) {
	return s[[2]string{follower, target}], nil
}

type stubMutual map[[2]string]bool

func (s stubMutual) IsMutual(_ context.Context, a, b string) (bool, error) {
	return s[[2]string{a, b}] || s[[2]string{b, a}], nil
}

func (s stubMutual) FollowedSince(context.Context, string, string) (int64, bool, error) {
	return 0, false, nil
}

type stubFeedGroups map[string]map[string]bool

func (s stubFeedGroups) IsMemberOfAny(_ context.Context, owner string, groupIDs []string, member string) (bool, error) {
	for _, g := range groupIDs {
		if s[owner+":"+g][member] {
			return true, nil
		}
	}
	return false, nil
}

type stubBlocking map[[2]string]bool

func (s stubBlocking) BlockRelations(_ context.Context, viewer, target string, _ int64) (bool, bool, bool, error) {
	return s[[2]string{viewer, target}], s[[2]string{target, viewer}], false, nil
}

func TestVisibilityMatrix(t *testing.T) {
	chk := Checker{
		Following:  stubFollowing{{"follower-1", "author-1"}: true, {"mutual-1", "author-1"}: true, {"author-1", "mutual-1"}: true},
		Mutual:     stubMutual{{"mutual-1", "author-1"}: true},
		FeedGroups: stubFeedGroups{"author-1:grp-vip": {"vip-1": true}},
		Blocking:   stubBlocking{{"author-1", "blocked-1"}: true, {"blocked-2", "author-1"}: true},
	}

	base := api.Moment{
		MomentID:        "m-1",
		AuthorAccountID: "author-1",
		AuthorUID:       100,
		Status:          api.StatusPublished,
	}

	cases := []struct {
		name       string
		viewer     string
		visibility string
		groups     []string
		status     string
		allowDraft bool
		wantOK     bool
		wantReason string
	}{
		{"public guest", "", api.VisibilityPublic, nil, api.StatusPublished, false, true, ""},
		{"public blocked by author", "blocked-1", api.VisibilityPublic, nil, api.StatusPublished, false, false, "blocked"},
		{"public viewer blocked author", "blocked-2", api.VisibilityPublic, nil, api.StatusPublished, false, false, "blocked"},
		{"followers_only guest", "", api.VisibilityFollowersOnly, nil, api.StatusPublished, false, false, "followers_only"},
		{"followers_only non-follower", "stranger", api.VisibilityFollowersOnly, nil, api.StatusPublished, false, false, "followers_only"},
		{"followers_only follower", "follower-1", api.VisibilityFollowersOnly, nil, api.StatusPublished, false, true, ""},
		{"followers_only author self", "author-1", api.VisibilityFollowersOnly, nil, api.StatusPublished, false, true, ""},
		{"mutual_only follower only", "follower-1", api.VisibilityMutualOnly, nil, api.StatusPublished, false, false, "mutual_only"},
		{"mutual_only mutual", "mutual-1", api.VisibilityMutualOnly, nil, api.StatusPublished, false, true, ""},
		{"groups_only non-member", "follower-1", api.VisibilityGroupsOnly, []string{"grp-vip"}, api.StatusPublished, false, false, "groups_only"},
		{"groups_only member", "vip-1", api.VisibilityGroupsOnly, []string{"grp-vip"}, api.StatusPublished, false, true, ""},
		{"private stranger", "mutual-1", api.VisibilityPrivate, nil, api.StatusPublished, false, false, "private"},
		{"private self", "author-1", api.VisibilityPrivate, nil, api.StatusPublished, false, true, ""},
		{"pending author detail", "author-1", api.VisibilityPublic, nil, api.StatusPending, true, true, ""},
		{"pending author feed", "author-1", api.VisibilityPublic, nil, api.StatusPending, false, false, "unavailable"},
		{"pending stranger", "follower-1", api.VisibilityPublic, nil, api.StatusPending, true, false, "unavailable"},
		{"archived author", "author-1", api.VisibilityPublic, nil, api.StatusArchived, true, false, "archived"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base
			m.Visibility = tc.visibility
			m.AllowedGroupIDs = tc.groups
			m.Status = tc.status
			ok, reason, err := chk.CanView(t.Context(), tc.viewer, m, tc.allowDraft)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ok != tc.wantOK || reason != tc.wantReason {
				t.Fatalf("CanView() = (%v, %q), want (%v, %q)", ok, reason, tc.wantOK, tc.wantReason)
			}
		})
	}
}

func TestCanMentionPrivacyAndBlocking(t *testing.T) {
	chk := Checker{
		Following: stubFollowing{{"actor-follow", "target-1"}: true},
		Mutual:    stubMutual{{"actor-mutual", "target-1"}: true},
		Blocking:  stubBlocking{{"target-1", "actor-blocked"}: true},
	}

	if ok, err := chk.CanMention(t.Context(), "actor-blocked", "target-1", 200, "everyone"); err != nil || ok {
		t.Fatalf("blocked actor must not mention target: ok=%v err=%v", ok, err)
	}
	if ok, err := chk.CanMention(t.Context(), "stranger", "target-1", 200, "everyone"); err != nil || !ok {
		t.Fatalf("everyone must allow mention: ok=%v err=%v", ok, err)
	}
	if ok, err := chk.CanMention(t.Context(), "stranger", "target-1", 200, "none"); err != nil || ok {
		t.Fatalf("none must deny mention: ok=%v err=%v", ok, err)
	}
	if ok, err := chk.CanMention(t.Context(), "stranger", "target-1", 200, "followers"); err != nil || ok {
		t.Fatalf("followers must deny non-follower: ok=%v err=%v", ok, err)
	}
	if ok, err := chk.CanMention(t.Context(), "actor-follow", "target-1", 200, "followers"); err != nil || !ok {
		t.Fatalf("followers must allow follower: ok=%v err=%v", ok, err)
	}
	if ok, err := chk.CanMention(t.Context(), "actor-follow", "target-1", 200, "mutual"); err != nil || ok {
		t.Fatalf("mutual must deny one-way follower: ok=%v err=%v", ok, err)
	}
	if ok, err := chk.CanMention(t.Context(), "actor-mutual", "target-1", 200, "mutual"); err != nil || !ok {
		t.Fatalf("mutual must allow mutual friend: ok=%v err=%v", ok, err)
	}
	if ok, err := chk.CanMention(t.Context(), "target-1", "target-1", 200, "none"); err != nil || !ok {
		t.Fatalf("self mention must always succeed: ok=%v err=%v", ok, err)
	}
}
