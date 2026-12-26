package contributions_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/contributions"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type stubBlocking struct{ blocked bool }

func (b stubBlocking) BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error) {
	return b.blocked, false, false, nil
}

type mockStore struct {
	api.Store
	circles map[string]api.Circle
	posts   map[string]api.CirclePost
	members map[string]api.Member
	bans    map[string]api.CircleBan
	cleaned []string
}

func (m *mockStore) GetCircle(_ context.Context, id string) (api.Circle, error) {
	c, ok := m.circles[id]
	if !ok {
		return api.Circle{}, api.ErrCircleNotFound
	}
	return c, nil
}

func (m *mockStore) BatchGetCircles(_ context.Context, ids []string) (map[string]api.Circle, error) {
	out := make(map[string]api.Circle, len(ids))
	for _, id := range ids {
		if c, ok := m.circles[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (m *mockStore) GetPost(_ context.Context, id string) (api.CirclePost, error) {
	p, ok := m.posts[id]
	if !ok {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	return p, nil
}

func (m *mockStore) BatchGetPosts(_ context.Context, ids []string) (map[string]api.CirclePost, error) {
	out := make(map[string]api.CirclePost, len(ids))
	for _, id := range ids {
		if p, ok := m.posts[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (m *mockStore) ListFeedPosts(_ context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
	var out []content.FeedItem
	for _, p := range m.posts {
		if p.Status == api.PostStatusActive {
			out = append(out, content.FeedItem{
				Kind:            "circle_post",
				ID:              p.PostID,
				Title:           p.Title,
				AuthorAccountID: p.AuthorAccountID,
				AuthorUID:       p.AuthorUID,
				CreatedAt:       p.CreatedAt,
			})
		}
	}
	return out, false, nil
}

func (m *mockStore) GetMember(_ context.Context, circleID, accountID string) (api.Member, bool, error) {
	mem, ok := m.members[circleID+":"+accountID]
	return mem, ok, nil
}

func (m *mockStore) ActiveBan(_ context.Context, circleID, accountID string, _ int64) (api.CircleBan, bool, error) {
	b, ok := m.bans[circleID+":"+accountID]
	return b, ok, nil
}

func (m *mockStore) ListSpacePosts(_ context.Context, q api.SpacePostsQuery) ([]api.CirclePost, bool, error) {
	var out []api.CirclePost
	for _, p := range m.posts {
		if p.AuthorAccountID == q.AuthorAccountID && p.Status == api.PostStatusActive {
			if c := m.circles[p.CircleID]; c.Status == api.CircleStatusActive && c.JoinMode != api.JoinModeInvitePrivate {
				out = append(out, p)
			}
		}
	}
	return out, false, nil
}

func (m *mockStore) CountSpacePosts(ctx context.Context, q api.SpacePostsQuery) (int64, error) {
	rows, _, err := m.ListSpacePosts(ctx, q)
	return int64(len(rows)), err
}

func (m *mockStore) ListPostsByTagIDs(_ context.Context, q content.TagContentQuery) ([]api.CirclePost, bool, error) {
	var out []api.CirclePost
	for _, p := range m.posts {
		if p.Status != api.PostStatusActive {
			continue
		}
		c := m.circles[p.CircleID]
		if c.Status != api.CircleStatusActive || c.JoinMode == api.JoinModeInvitePrivate {
			continue
		}
		if len(q.BlockedAuthors) > 0 && slices.Contains(q.BlockedAuthors, p.AuthorAccountID) {
			continue
		}
		if len(q.BlockedTagIDs) > 0 && slices.ContainsFunc(p.TagIDs, func(id int64) bool { return slices.Contains(q.BlockedTagIDs, id) }) {
			continue
		}
		if slices.ContainsFunc(p.TagIDs, func(id int64) bool { return slices.Contains(q.TagIDs, id) }) {
			out = append(out, p)
		}
	}
	return out, false, nil
}

func (m *mockStore) CountPostsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	rows, _, err := m.ListPostsByTagIDs(ctx, content.TagContentQuery{TagIDs: tagIDs})
	return int64(len(rows)), err
}

func (m *mockStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	return api.ExportBundle{
		Circles:      []api.Circle{m.circles["c-pub"]},
		Memberships:  []api.Member{{CircleID: "c-pub", AccountID: accountID, UID: 100, Role: api.RoleOwner}},
		Posts:        []api.CirclePost{m.posts["p-pub"]},
		JoinRequests: []api.JoinRequest{},
		Checkins:     []api.CheckinRecord{{CircleID: "c-pub", AccountID: accountID, UID: 100, DayKey: "2026-12-06", ExpAwarded: 10, StreakDays: 1}},
	}, nil
}

func (m *mockStore) CleanupAccountData(_ context.Context, accountID string) error {
	m.cleaned = append(m.cleaned, accountID)
	return nil
}

func TestPassiveContributions(t *testing.T) {
	ctx := context.Background()
	st := &mockStore{
		circles: map[string]api.Circle{
			"c-pub": {
				CircleID: "c-pub", Slug: "synthwave", Name: "Synthwave", Description: "Retro music",
				Icon: "icon-1", JoinMode: api.JoinModeOpen, Status: api.CircleStatusActive, OwnerUID: 100, CreatedAt: 1000,
			},
			"c-priv": {
				CircleID: "c-priv", Slug: "secret", Name: "Secret Lab", Description: "Members only",
				JoinMode: api.JoinModeInvitePrivate, Status: api.CircleStatusActive, OwnerUID: 100, CreatedAt: 1000,
			},
		},
		posts: map[string]api.CirclePost{
			"p-pub": {
				PostID: "p-pub", CircleID: "c-pub", AuthorAccountID: "acc-1", AuthorUID: 100,
				Title: "Best Synths", Body: "DX7 and Juno", MediaKeys: []string{"img-1"}, TagIDs: []int64{42, 77},
				Status: api.PostStatusActive, ReplyCount: 5, CreatedAt: 2000, UpdatedAt: 2000,
			},
			"p-locked": {
				PostID: "p-locked", CircleID: "c-pub", AuthorAccountID: "acc-1", AuthorUID: 100,
				Title: "Announcement", Body: "Read rules", Status: api.PostStatusActive, Locked: true, CreatedAt: 2100,
			},
			"p-priv": {
				PostID: "p-priv", CircleID: "c-priv", AuthorAccountID: "acc-1", AuthorUID: 100,
				Title: "Private Notes", Body: "Top secret", TagIDs: []int64{42}, Status: api.PostStatusActive, CreatedAt: 2200,
			},
		},
		members: map[string]api.Member{
			"c-priv:acc-member": {CircleID: "c-priv", AccountID: "acc-member", UID: 200, Role: api.RoleMember},
		},
		bans: map[string]api.CircleBan{
			"c-pub:acc-muted": {CircleID: "c-pub", AccountID: "acc-muted", Kind: api.BanKindMute},
		},
	}

	// 1. space.works@1
	sp := contributions.NewSpaceProvider(st)
	works, hasMore, err := sp.ListWorks(ctx, content.SpaceQuery{AuthorAccountID: "acc-1", Limit: 10})
	if err != nil || hasMore || len(works) != 2 {
		t.Fatalf("ListWorks: len=%d hasMore=%v err=%v", len(works), hasMore, err)
	}
	resolved, err := sp.ResolveWorks(ctx, "acc-outsider", []string{"p-pub", "p-priv"})
	if err != nil || len(resolved) != 1 || resolved["p-pub"].ID != "p-pub" {
		t.Fatalf("ResolveWorks outsider should not see private post: %+v err=%v", resolved, err)
	}
	resolvedMem, err := sp.ResolveWorks(ctx, "acc-member", []string{"p-pub", "p-priv"})
	if err != nil || len(resolvedMem) != 2 {
		t.Fatalf("ResolveWorks member should see private post: %+v err=%v", resolvedMem, err)
	}

	// 2. content.embed-resolvers@1
	cEmb := contributions.NewCircleEmbedResolver(st)
	cCards, err := cEmb.BatchResolve(ctx, "", []string{"c-pub", "missing"})
	if err != nil || !cCards["c-pub"].Available || cCards["missing"].Available {
		t.Fatalf("circle embed cards: %+v err=%v", cCards, err)
	}
	pEmb := contributions.NewPostEmbedResolver(st)
	pCards, err := pEmb.BatchResolve(ctx, "acc-outsider", []string{"p-pub", "p-priv"})
	if err != nil || !pCards["p-pub"].Available || pCards["p-priv"].Available || pCards["p-priv"].Reason != "private_circle" {
		t.Fatalf("post embed cards: %+v err=%v", pCards, err)
	}

	// 3. comments.targets@1 (open, locked, private, muted, blocked)
	ct := contributions.NewCommentTargetResolver(st, nil, stubBlocking{blocked: false}, fixedClock{t: time.UnixMilli(3000)})
	resOpen, found, err := ct.Resolve(ctx, "p-pub", "acc-viewer", "")
	if err != nil || !found || !resOpen.Accessible || resOpen.Policy.Mode != "open" {
		t.Fatalf("open comment target: %+v found=%v err=%v", resOpen, found, err)
	}
	resLocked, found, err := ct.Resolve(ctx, "p-locked", "acc-viewer", "")
	if err != nil || !found || !resLocked.Accessible || resLocked.Policy.Mode != "closed" {
		t.Fatalf("locked comment target should be closed: %+v found=%v err=%v", resLocked, found, err)
	}
	resMuted, found, err := ct.Resolve(ctx, "p-pub", "acc-muted", "")
	if err != nil || !found || resMuted.Accessible || resMuted.DenyingReason != "circle_muted" {
		t.Fatalf("muted user comment target should deny: %+v", resMuted)
	}
	resPriv, found, err := ct.Resolve(ctx, "p-priv", "acc-outsider", "")
	if err != nil || !found || resPriv.Accessible || resPriv.DenyingReason != "private_circle" {
		t.Fatalf("private circle comment target should deny outsider: %+v", resPriv)
	}
	ctBlocked := contributions.NewCommentTargetResolver(st, nil, stubBlocking{blocked: true}, fixedClock{t: time.UnixMilli(3000)})
	resBlocked, found, err := ctBlocked.Resolve(ctx, "p-pub", "acc-viewer", "")
	if err != nil || !found || resBlocked.Accessible || resBlocked.DenyingReason != "blocked" {
		t.Fatalf("blocked user comment target should deny: %+v", resBlocked)
	}

	// 4. embed.metadata@1
	cm := contributions.NewCircleEmbedMetadataProvider(st)
	metaC, ok, err := cm.Resolve(ctx, "c-pub")
	if err != nil || !ok || metaC.CanonicalPath != "/circles/c-pub" {
		t.Fatalf("circle embed metadata: %+v ok=%v err=%v", metaC, ok, err)
	}
	if _, ok, _ := cm.Resolve(ctx, "c-priv"); ok {
		t.Fatal("private circle must not expose public embed metadata")
	}
	pm := contributions.NewPostEmbedMetadataProvider(st)
	metaP, ok, err := pm.Resolve(ctx, "p-pub")
	if err != nil || !ok || metaP.CanonicalPath != "/circle-posts/p-pub" || metaP.OEmbedType != "rich" {
		t.Fatalf("post embed metadata: %+v ok=%v err=%v", metaP, ok, err)
	}

	// 5. dataexport.sources@1 & accounts.cleanup@1
	exp := contributions.NewExportSource(st)
	if exp.ID != "circles" || exp.Filename != "circles-export.json" {
		t.Fatalf("unexpected export metadata: %+v", exp)
	}
	raw, err := exp.Export(ctx, "acc-1")
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"circles", "memberships", "posts", "joinRequests", "checkins"} {
		if _, exists := parsed[key]; !exists {
			t.Errorf("export missing camelCase key %q", key)
		}
	}

	cl := contributions.NewCleanupHook(st)
	if err := cl.AnonymizeAccount(ctx, "acc-1"); err != nil {
		t.Fatal(err)
	}
	if len(st.cleaned) != 1 || st.cleaned[0] != "acc-1" {
		t.Fatalf("cleanup hook did not invoke store: %+v", st.cleaned)
	}

	// 6. feed.sources@1 ("post") reuses ListFeedPosts and normalizes Kind to "post"
	fs := contributions.NewFeedSource(st)
	if fs.Kind != "post" {
		t.Fatalf("expected feed source kind=post, got %q", fs.Kind)
	}
	feedItems, hasMore, err := fs.ListFeed(ctx, content.FeedQuery{AuthorAccountIDs: []string{"acc-1"}, Limit: 10})
	if err != nil || hasMore || len(feedItems) == 0 {
		t.Fatalf("ListFeed failed: items=%+v hasMore=%v err=%v", feedItems, hasMore, err)
	}
	for _, it := range feedItems {
		if it.Kind != "post" {
			t.Fatalf("expected normalized Kind=post on feed item, got %+v", it)
		}
	}

	// 7. tags.content-sources@1 ("post") excludes invite_private circle posts
	ts := contributions.NewTagContentSource(st)
	if ts.Kind != "post" {
		t.Fatalf("expected tag content source kind=post, got %q", ts.Kind)
	}
	tagItems, tagMore, err := ts.ListByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{42}, Limit: 10})
	if err != nil || tagMore || len(tagItems) != 1 || tagItems[0].ID != "p-pub" || tagItems[0].Kind != "post" {
		t.Fatalf("ListByTagIDs should return only public circle post: items=%+v hasMore=%v err=%v", tagItems, tagMore, err)
	}
	tagCnt, err := ts.CountByTags(ctx, []int64{42})
	if err != nil || tagCnt != 1 {
		t.Fatalf("CountByTags: %d err=%v", tagCnt, err)
	}
}
