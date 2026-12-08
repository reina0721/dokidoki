package store

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/visibility"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type captureRefs struct {
	attached []string
	marked   []string
	detached []string
}

func (c *captureRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	c.attached = append(c.attached, owner+"|"+purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}
func (c *captureRefs) Mark(_ context.Context, entity, stage string) error {
	c.marked = append(c.marked, entity+"|"+stage)
	return nil
}
func (c *captureRefs) Detach(_ context.Context, owner, purpose, entity, slot string) error {
	c.detached = append(c.detached, owner+"|"+purpose+"|"+entity+"|"+slot)
	return nil
}

type stubAssetMeta map[string]AssetMetadata

func (s stubAssetMeta) BatchMetadata(_ context.Context, keys []string) (map[string]AssetMetadata, error) {
	out := map[string]AssetMetadata{}
	for _, k := range keys {
		if v, ok := s[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

type stubFollowing map[[2]string]bool

func (s stubFollowing) IsFollowing(_ context.Context, a, b string) (bool, error) {
	return s[[2]string{a, b}], nil
}

type stubMutual map[[2]string]bool

func (s stubMutual) IsMutual(_ context.Context, a, b string) (bool, error) {
	return s[[2]string{a, b}] || s[[2]string{b, a}], nil
}
func (s stubMutual) FollowedSince(context.Context, string, string) (int64, bool, error) {
	return 0, false, nil
}

type stubFeedGroups map[string]map[string]bool

func (s stubFeedGroups) IsMemberOfAny(_ context.Context, owner string, groups []string, member string) (bool, error) {
	for _, g := range groups {
		if s[owner+":"+g][member] {
			return true, nil
		}
	}
	return false, nil
}

func TestMomentStoreTransactionsAndSlots(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.moments", Schema())

	refs := &captureRefs{}
	st := &MomentStore{
		Store:      ds,
		References: refs,
		AssetMeta: stubAssetMeta{
			"img-1": {AssetKey: "img-1", Width: 1920, Height: 1080, BlurHash: "HASH1920"},
			"img-2": {AssetKey: "img-2", Width: 800, Height: 800, BlurHash: "HASH800"},
		},
		Visibility: visibility.Checker{
			Following:  stubFollowing{{"follower-1", "author-1"}: true, {"mutual-1", "author-1"}: true},
			Mutual:     stubMutual{{"mutual-1", "author-1"}: true},
			FeedGroups: stubFeedGroups{"author-1:grp-a": {"group-1": true}},
		},
	}

	// 1. Create note with image + live_photo; verify transactional Attach + AssetMeta hydration.
	root, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID: "author-1",
		AuthorUID:       100,
		Kind:            api.KindNote,
		Title:           "Spring Diary",
		Body:            "Cherry blossoms in Kyoto",
		Topics:          []string{"kyoto", "spring"},
		Media: []api.MediaItem{
			{Kind: api.MediaKindImage, ImageKey: "img-1"},
			{Kind: api.MediaKindLivePhoto, ImageKey: "img-2", MotionVideoKey: "mov-2"},
		},
		Visibility: api.VisibilityPublic,
		Status:     api.StatusPublished,
		Now:        1700000001000,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if root.MomentID == "" || root.Media[0].Width != 1920 || root.Media[0].BlurHash != "HASH1920" || root.Media[1].MotionVideoKey != "mov-2" {
		t.Fatalf("unexpected created moment: %+v", root)
	}
	if len(refs.attached) != 3 {
		t.Fatalf("expected 3 transactional asset attaches (2 image + 1 motion), got %v", refs.attached)
	}

	// 2. Patch media from 2 items down to 1 image -> verifies Detach of removed slots + Attach of kept slot.
	updatedMedia := []api.MediaItem{{Kind: api.MediaKindImage, ImageKey: "img-1"}}
	if _, err := st.Update(ctx, api.UpdateInput{
		MomentID:       root.MomentID,
		ActorAccountID: "author-1",
		Media:          &updatedMedia,
		Now:            1700000002000,
	}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if len(refs.detached) != 2 {
		t.Fatalf("expected 2 detached slots (media/1/image & media/1/motion), got %v", refs.detached)
	}

	// Restore live_photo for asset-use scanner verification later via a second moment.
	second, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID: "author-1",
		AuthorUID:       100,
		Kind:            api.KindShort,
		Body:            "Followers only live photo",
		Media:           []api.MediaItem{{Kind: api.MediaKindLivePhoto, ImageKey: "img-2", MotionVideoKey: "mov-2"}},
		Visibility:      api.VisibilityFollowersOnly,
		Status:          api.StatusPublished,
		Now:             1700000003000,
	})
	if err != nil {
		t.Fatalf("Create second failed: %v", err)
	}

	// 3. Like idempotency + non-negative unlike
	lr1, err := st.SetLike(ctx, root.MomentID, "follower-1", 1700000003100)
	if err != nil || !lr1.Liked || lr1.LikeCount != 1 {
		t.Fatalf("unexpected SetLike 1: %+v err=%v", lr1, err)
	}
	lr2, err := st.SetLike(ctx, root.MomentID, "follower-1", 1700000003200)
	if err != nil || !lr2.Liked || lr2.LikeCount != 1 {
		t.Fatalf("expected idempotent SetLike count=1: %+v err=%v", lr2, err)
	}
	lr3, err := st.RemoveLike(ctx, root.MomentID, "follower-1")
	if err != nil || lr3.Liked || lr3.LikeCount != 0 {
		t.Fatalf("unexpected RemoveLike: %+v err=%v", lr3, err)
	}
	lr4, err := st.RemoveLike(ctx, root.MomentID, "follower-1")
	if err != nil || lr4.LikeCount != 0 {
		t.Fatalf("expected non-negative RemoveLike idempotency: %+v err=%v", lr4, err)
	}

	// 4. Repost chain root flattening & atomic repostCount inc/dec
	repost1, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID: "follower-1",
		AuthorUID:       101,
		Kind:            api.KindShort,
		Body:            "Quote reposting root",
		Repost:          &api.RepostInfo{Mode: api.RepostModeQuote, ParentMomentID: root.MomentID},
		Visibility:      api.VisibilityPublic,
		Status:          api.StatusPublished,
		Now:             1700000004000,
	})
	if err != nil {
		t.Fatalf("Create repost1 failed: %v", err)
	}
	repost2, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID: "mutual-1",
		AuthorUID:       102,
		Kind:            api.KindShort,
		Repost:          &api.RepostInfo{Mode: api.RepostModeFast, ParentMomentID: repost1.MomentID},
		Visibility:      api.VisibilityPublic,
		Status:          api.StatusPublished,
		Now:             1700000005000,
	})
	if err != nil {
		t.Fatalf("Create repost2 failed: %v", err)
	}
	if repost2.Repost.RootMomentID != root.MomentID || repost2.Repost.ParentMomentID != repost1.MomentID {
		t.Fatalf("expected flattened chain root=%s, got %+v", root.MomentID, repost2.Repost)
	}
	gotRoot, _, _ := st.GetByID(ctx, root.MomentID)
	gotRep1, _, _ := st.GetByID(ctx, repost1.MomentID)
	if gotRoot.RepostCount != 2 || gotRep1.RepostCount != 1 {
		t.Fatalf("expected root.RepostCount=2 and repost1.RepostCount=1, got root=%d rep1=%d", gotRoot.RepostCount, gotRep1.RepostCount)
	}

	// Delete repost2 -> decrements both repost1 and root cleanly and archives to removed-moments
	if err := st.Delete(ctx, repost2.MomentID, "mutual-1", false, 1700000006000); err != nil {
		t.Fatalf("Delete repost2 failed: %v", err)
	}
	gotRoot, _, _ = st.GetByID(ctx, root.MomentID)
	gotRep1, _, _ = st.GetByID(ctx, repost1.MomentID)
	if gotRoot.RepostCount != 1 || gotRep1.RepostCount != 0 {
		t.Fatalf("expected post-delete root.RepostCount=1 and repost1.RepostCount=0, got root=%d rep1=%d", gotRoot.RepostCount, gotRep1.RepostCount)
	}
	removedCount, err := ds.Collection(colRemovedMoments).Count(ctx, datastore.Eq("momentId", repost2.MomentID))
	if err != nil || removedCount != 1 {
		t.Fatalf("expected archived doc in removed-moments, count=%d err=%v", removedCount, err)
	}

	// 5. Private + groups_only + pending moments -> verify CursorByAuthors visibility filtering & Space queries
	privMoment, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID: "author-1",
		AuthorUID:       100,
		Kind:            api.KindShort,
		Body:            "Private secret",
		Visibility:      api.VisibilityPrivate,
		Status:          api.StatusPublished,
		Now:             1700000007000,
	})
	if err != nil {
		t.Fatal(err)
	}
	grpMoment, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID: "author-1",
		AuthorUID:       100,
		Kind:            api.KindShort,
		Body:            "Group A only",
		Visibility:      api.VisibilityGroupsOnly,
		AllowedGroupIDs: []string{"grp-a"},
		Status:          api.StatusPublished,
		Now:             1700000008000,
	})
	if err != nil {
		t.Fatal(err)
	}
	pendingMoment, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID: "author-1",
		AuthorUID:       100,
		Kind:            api.KindShort,
		Body:            "Waiting review",
		Visibility:      api.VisibilityPublic,
		Status:          api.StatusPending,
		Now:             1700000009000,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Stranger sees only public root (1 moment)
	strangerFeed, _, err := st.CursorByAuthors(ctx, "stranger", []string{"author-1"}, 0, "", 10)
	if err != nil || len(strangerFeed) != 1 || strangerFeed[0].MomentID != root.MomentID {
		t.Fatalf("stranger should see only public root, got %+v err=%v", strangerFeed, err)
	}
	// Follower sees public root + followers_only second (2 moments)
	followerFeed, _, err := st.CursorByAuthors(ctx, "follower-1", []string{"author-1"}, 0, "", 10)
	if err != nil || len(followerFeed) != 2 {
		t.Fatalf("follower should see 2 moments, got %d err=%v", len(followerFeed), err)
	}
	// Group member sees public root + groups_only grpMoment (2 moments)
	groupFeed, _, err := st.CursorByAuthors(ctx, "group-1", []string{"author-1"}, 0, "", 10)
	if err != nil || len(groupFeed) != 2 || groupFeed[0].MomentID != grpMoment.MomentID {
		t.Fatalf("group member should see grpMoment + root, got %+v err=%v", groupFeed, err)
	}

	// Space queries (ListSpaceWorks + CountSpaceWorks)
	spaceCount, err := st.CountSpaceWorks(ctx, content.SpaceQuery{AuthorAccountID: "author-1", ViewerAccountID: "follower-1"})
	if err != nil || spaceCount != 2 {
		t.Fatalf("expected CountSpaceWorks=2 for follower-1, got %d err=%v", spaceCount, err)
	}
	spaceWorks, _, err := st.ListSpaceWorks(ctx, content.SpaceQuery{AuthorAccountID: "author-1", ViewerAccountID: "follower-1", Sort: "popular", Limit: 10})
	if err != nil || len(spaceWorks) != 2 || spaceWorks[0].ID != root.MomentID {
		t.Fatalf("expected popular sort placing root first, got %+v err=%v", spaceWorks, err)
	}

	// 6. AssetReader scans both community-moments and removed-moments for image and motion slots
	if err := st.Delete(ctx, second.MomentID, "author-1", false, 1700000010000); err != nil {
		t.Fatal(err)
	}
	var slots []string
	reader := AssetReader{Store: ds}
	if err := reader.AssetUses(ctx, 10, func(pg media.Page) error {
		for _, u := range pg.Uses {
			slots = append(slots, u.Entity+"|"+u.Slot)
		}
		return nil
	}); err != nil {
		t.Fatalf("AssetUses scan failed: %v", err)
	}
	for _, want := range []string{
		"moment/" + root.MomentID + "|media/0/image",
		"moment/" + second.MomentID + "|media/0/image",
		"moment/" + second.MomentID + "|media/0/motion",
	} {
		if !slices.Contains(slots, want) {
			t.Fatalf("AssetReader missing expected slot %q in %v", want, slots)
		}
	}

	// 7. Data export + Account cleanup anonymization
	exported, err := st.ExportAccountData(ctx, "author-1")
	if err != nil {
		t.Fatalf("ExportAccountData failed: %v", err)
	}
	var parsedExport struct {
		Moments []api.Moment `json:"moments"`
	}
	if err := json.Unmarshal(exported, &parsedExport); err != nil || len(parsedExport.Moments) == 0 {
		t.Fatalf("unexpected export payload: %s err=%v", string(exported), err)
	}

	if err := st.AnonymizeAccount(ctx, "author-1"); err != nil {
		t.Fatalf("AnonymizeAccount failed: %v", err)
	}
	// Private and pending moments MUST be deleted; public published root MUST remain!
	if _, found, _ := st.GetByID(ctx, privMoment.MomentID); found {
		t.Fatalf("expected private moment %s deleted by anonymization", privMoment.MomentID)
	}
	if _, found, _ := st.GetByID(ctx, pendingMoment.MomentID); found {
		t.Fatalf("expected pending moment %s deleted by anonymization", pendingMoment.MomentID)
	}
	if _, found, _ := st.GetByID(ctx, root.MomentID); !found {
		t.Fatalf("expected public published moment %s preserved after anonymization", root.MomentID)
	}

	// 8. TagIDs persistence, ListPublic ExcludedTagIDs, and tags.content-sources@1 store queries.
	taggedPub, err := st.Create(ctx, api.CreateInput{
		AuthorAccountID:             "author-2",
		AuthorUID:                   200,
		Kind:                        api.KindShort,
		Body:                        "Tagged public moment",
		TagIDs:                      []int64{501, 502},
		Visibility:                  api.VisibilityPublic,
		ContainsCommercialPromotion: true,
		DisclosureLabel:             "Sponsored",
		Status:                      api.StatusPublished,
		Now:                         1700000011000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(taggedPub.TagIDs, []int64{501, 502}) || !taggedPub.ContainsCommercialPromotion || taggedPub.DisclosureLabel != "Sponsored" {
		t.Fatalf("unexpected persisted Phase 4 fields: %+v", taggedPub)
	}
	pubFiltered, _, err := st.ListPublic(ctx, api.PublicListQuery{ExcludedTagIDs: []int64{502}, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range pubFiltered {
		if m.MomentID == taggedPub.MomentID {
			t.Fatalf("expected ExcludedTagIDs to filter out %s", taggedPub.MomentID)
		}
	}
	byTags, hasMore, err := st.ListMomentsByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{501}, Limit: 10})
	if err != nil || hasMore || len(byTags) != 1 || byTags[0].MomentID != taggedPub.MomentID {
		t.Fatalf("ListMomentsByTagIDs failed: %+v hasMore=%v err=%v", byTags, hasMore, err)
	}
	byTagsBlocked, _, err := st.ListMomentsByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{501}, BlockedTagIDs: []int64{502}, Limit: 10})
	if err != nil || len(byTagsBlocked) != 0 {
		t.Fatalf("expected BlockedTagIDs to exclude tagged moment: %+v err=%v", byTagsBlocked, err)
	}
	tagCnt, err := st.CountMomentsByTagIDs(ctx, []int64{501})
	if err != nil || tagCnt != 1 {
		t.Fatalf("expected CountMomentsByTagIDs=1, got %d err=%v", tagCnt, err)
	}
}
