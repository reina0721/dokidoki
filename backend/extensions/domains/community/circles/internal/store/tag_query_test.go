package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestCircleStoreTagQueriesPrivacyAndExcludedFilters(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.circles", Schema())

	stats, err := ds.Inspect(ctx, circlePostsCollection)
	if err != nil {
		t.Fatalf("Inspect(%s): %v", circlePostsCollection, err)
	}
	var foundTagIdx bool
	for _, idx := range stats.Indexes {
		if idx.Name == "circle_posts_status_tagIds_createdAt_desc" {
			foundTagIdx = true
		}
	}
	if !foundTagIdx {
		t.Fatalf("expected index circle_posts_status_tagIds_createdAt_desc on %s, got %+v", circlePostsCollection, stats.Indexes)
	}

	st := &CircleStore{Store: ds}
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC).UnixMilli()

	pubCircle, _, err := st.CreateCircle(ctx, api.CreateCircleInput{
		Slug:           "public-tag-circle",
		Name:           "Public Tag Circle",
		Category:       "tech",
		JoinMode:       api.JoinModeOpen,
		Status:         api.CircleStatusActive,
		OwnerAccountID: "acc-owner",
		OwnerUID:       1,
		Now:            now,
	})
	if err != nil {
		t.Fatal(err)
	}
	privCircle, _, err := st.CreateCircle(ctx, api.CreateCircleInput{
		Slug:           "private-tag-circle",
		Name:           "Private Tag Circle",
		Category:       "tech",
		JoinMode:       api.JoinModeInvitePrivate,
		Status:         api.CircleStatusActive,
		OwnerAccountID: "acc-owner",
		OwnerUID:       1,
		Now:            now + 100,
	})
	if err != nil {
		t.Fatal(err)
	}

	p1, err := st.CreatePost(ctx, api.CreatePostInput{
		CircleID:        pubCircle.CircleID,
		AuthorAccountID: "acc-owner",
		AuthorUID:       1,
		Title:           "Public Post 1",
		Body:            "Visible in tag feed",
		TagIDs:          []int64{10, 20},
		Status:          api.PostStatusActive,
		Now:             now + 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := st.CreatePost(ctx, api.CreatePostInput{
		CircleID:        pubCircle.CircleID,
		AuthorAccountID: "acc-other",
		AuthorUID:       2,
		Title:           "Public Post 2",
		Body:            "Also visible",
		TagIDs:          []int64{20, 30},
		Status:          api.PostStatusActive,
		Now:             now + 2000,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Private circle post must NEVER leak into ListPostsByTagIDs / CountPostsByTagIDs!
	_, err = st.CreatePost(ctx, api.CreatePostInput{
		CircleID:        privCircle.CircleID,
		AuthorAccountID: "acc-owner",
		AuthorUID:       1,
		Title:           "Secret Tagged Post",
		Body:            "Private circle only",
		TagIDs:          []int64{20},
		Status:          api.PostStatusActive,
		Now:             now + 3000,
	})
	if err != nil {
		t.Fatal(err)
	}

	byTag, hasMore, err := st.ListPostsByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{20}, Limit: 10})
	if err != nil || hasMore || len(byTag) != 2 || byTag[0].PostID != p2.PostID || byTag[1].PostID != p1.PostID {
		t.Fatalf("ListPostsByTagIDs should return only public circle posts ordered newest-first: rows=%+v hasMore=%v err=%v", byTag, hasMore, err)
	}
	cnt, err := st.CountPostsByTagIDs(ctx, []int64{20})
	if err != nil || cnt != 2 {
		t.Fatalf("CountPostsByTagIDs should exclude private circle: got %d err=%v", cnt, err)
	}

	// Blocked tag & author filtering in ListPosts
	filtered, total, err := st.ListPosts(ctx, api.ListPostsQuery{
		CircleID:        pubCircle.CircleID,
		ExcludedAuthors: []string{"acc-other"},
		ExcludedTagIDs:  []int64{30},
		Page:            1,
		PageSize:        10,
	})
	if err != nil || total != 1 || len(filtered) != 1 || filtered[0].PostID != p1.PostID {
		t.Fatalf("ListPosts excluded filters: total=%d rows=%+v err=%v", total, filtered, err)
	}
	// Verify tagIds update works cleanly
	updated, err := st.UpdatePost(ctx, api.UpdatePostInput{
		PostID:         p1.PostID,
		ActorAccountID: "acc-owner",
		TagIDs:         []int64{99},
		TagIDsSet:      true,
		Now:            now + 4000,
	})
	if err != nil || len(updated.TagIDs) != 1 || updated.TagIDs[0] != 99 {
		t.Fatalf("UpdatePost tagIds: %+v err=%v", updated.TagIDs, err)
	}
}

func TestCircleStoreInvitesModerationAssetsAndCleanup(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.circles", Schema())
	st := &CircleStore{Store: ds}
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC).UnixMilli()

	circle, _, err := st.CreateCircle(ctx, api.CreateCircleInput{
		Slug:           "invite-circle",
		Name:           "Invite Circle",
		Category:       "tech",
		Icon:           "icon-key-1",
		Banner:         "banner-key-1",
		JoinMode:       api.JoinModeInvitePrivate,
		Status:         api.CircleStatusActive,
		OwnerAccountID: "acc-owner",
		OwnerUID:       1,
		Now:            now,
	})
	if err != nil {
		t.Fatalf("CreateCircle: %v", err)
	}

	// Single-use invite exercises FieldCmp("usedCount", OpLt, "maxUses") and Exists("expiresAt", false).
	limited, err := st.CreateInvite(ctx, api.CreateInviteInput{
		CircleID:         circle.CircleID,
		CreatorAccountID: "acc-owner",
		CreatorUID:       1,
		MaxUses:          1,
		ExpiresAt:        0,
		Now:              now + 100,
	})
	if err != nil {
		t.Fatalf("CreateInvite(limited): %v", err)
	}
	if _, err := st.RedeemInviteAndJoin(ctx, circle.CircleID, limited.Code, "acc-u2", 2, nil, now+200); err != nil {
		t.Fatalf("RedeemInviteAndJoin(first use): %v", err)
	}
	if _, err := st.RedeemInviteAndJoin(ctx, circle.CircleID, limited.Code, "acc-u3", 3, nil, now+300); !errors.Is(err, api.ErrInvalidInvite) {
		t.Fatalf("RedeemInviteAndJoin(exhausted): got %v, want ErrInvalidInvite", err)
	}

	// Unlimited invite with future expiry.
	unlimited, err := st.CreateInvite(ctx, api.CreateInviteInput{
		CircleID:         circle.CircleID,
		CreatorAccountID: "acc-owner",
		CreatorUID:       1,
		MaxUses:          0,
		ExpiresAt:        now + 10_000,
		Now:              now + 350,
	})
	if err != nil {
		t.Fatalf("CreateInvite(unlimited): %v", err)
	}
	if _, err := st.RedeemInviteAndJoin(ctx, circle.CircleID, unlimited.Code, "acc-u3", 3, nil, now+400); err != nil {
		t.Fatalf("RedeemInviteAndJoin(unlimited): %v", err)
	}
	if _, err := st.RedeemInviteAndJoin(ctx, circle.CircleID, unlimited.Code, "acc-u4", 4, nil, now+20_000); !errors.Is(err, api.ErrInvalidInvite) {
		t.Fatalf("RedeemInviteAndJoin(expired): got %v, want ErrInvalidInvite", err)
	}

	// Join request approval + CheckIn + Ban/LiftBan.
	req, err := st.CreateJoinRequest(ctx, api.CreateJoinRequestInput{
		CircleID:  circle.CircleID,
		AccountID: "acc-u5",
		UID:       5,
		Message:   "hello",
		Now:       now + 500,
	})
	if err != nil {
		t.Fatalf("CreateJoinRequest: %v", err)
	}
	if _, _, err := st.ApproveJoinRequest(ctx, circle.CircleID, req.RequestID, "acc-owner", 1, "welcome", nil, now+600); err != nil {
		t.Fatalf("ApproveJoinRequest: %v", err)
	}
	checkin, err := st.CheckIn(ctx, api.CheckinInput{
		CircleID:     circle.CircleID,
		AccountID:    "acc-u5",
		UID:          5,
		DayKey:       "2026-12-08",
		YesterdayKey: "2026-12-07",
		BaseExp:      10,
		Now:          now + 700,
	})
	if err != nil || checkin.AlreadyCheckedIn || checkin.ExpAwarded != 10 {
		t.Fatalf("CheckIn: got %+v err=%v", checkin, err)
	}
	if _, err := st.UpsertBan(ctx, api.BanInput{
		CircleID:       circle.CircleID,
		TargetAccount:  "acc-u2",
		TargetUID:      2,
		Kind:           api.BanKindMute,
		Reason:         "spam",
		ActorAccountID: "acc-owner",
		ActorUID:       1,
		ExpiresAt:      0,
		Now:            now + 800,
	}); err != nil {
		t.Fatalf("UpsertBan: %v", err)
	}
	bans, totalBans, err := st.ListBans(ctx, circle.CircleID, now+850, 1, 10)
	if err != nil || totalBans != 1 || len(bans) != 1 {
		t.Fatalf("ListBans: total=%d rows=%+v err=%v", totalBans, bans, err)
	}
	if err := st.LiftBan(ctx, circle.CircleID, 2, "acc-owner", 1, "ok", now+900); err != nil {
		t.Fatalf("LiftBan: %v", err)
	}

	// Post with media -> AssetReader + ModerationRemove + ModerationRestore.
	post, err := st.CreatePost(ctx, api.CreatePostInput{
		CircleID:        circle.CircleID,
		AuthorAccountID: "acc-u5",
		AuthorUID:       5,
		Title:           "Media Post",
		Body:            "Contains an image",
		MediaKeys:       []string{"post-media-1"},
		Status:          api.PostStatusActive,
		Now:             now + 1000,
	})
	if err != nil {
		t.Fatalf("CreatePost: %v", err)
	}
	reader := &AssetReader{Store: ds}
	var uses []media.Use
	if err := reader.AssetUses(ctx, 100, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses: %v", err)
	}
	if len(uses) != 3 {
		t.Fatalf("AssetUses: expected 3 (icon, banner, post media), got %+v", uses)
	}
	if err := st.RemovePostByModerator(ctx, post.PostID, "acc-owner", 1, "review", now+1100); err != nil {
		t.Fatalf("RemovePostByModerator: %v", err)
	}
	if err := st.ModerationRestore(ctx, post.PostID, "acc-owner", "restored"); err != nil {
		t.Fatalf("ModerationRestore: %v", err)
	}

	// Export + Cleanup.
	bundle, err := st.ExportAccountData(ctx, "acc-u5")
	if err != nil || len(bundle.Memberships) != 1 || len(bundle.Posts) != 1 || len(bundle.Checkins) != 1 {
		t.Fatalf("ExportAccountData: %+v err=%v", bundle, err)
	}
	if err := st.CleanupAccountData(ctx, "acc-u5"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	after, err := st.ExportAccountData(ctx, "acc-u5")
	if err != nil || len(after.Memberships) != 0 || len(after.Checkins) != 0 {
		t.Fatalf("ExportAccountData after cleanup: %+v err=%v", after, err)
	}
}
