package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/richparse"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/targets"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type stubVideoResolver struct {
	videos map[string]ResolvedVideo
}

func (r stubVideoResolver) Resolve(_ context.Context, ref string) (ResolvedVideo, bool, error) {
	v, ok := r.videos[ref]
	return v, ok, nil
}

type stubProfiles struct {
	byAcct map[string]ProfileCard
	byUID  map[int64]ProfileCard
	calls  int
}

func (p *stubProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	p.calls++
	out := make(map[string]ProfileCard, len(ids))
	for _, id := range ids {
		if c, ok := p.byAcct[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (p *stubProfiles) BatchByUIDs(_ context.Context, uids []int64) (map[int64]ProfileCard, error) {
	out := make(map[int64]ProfileCard, len(uids))
	for _, uid := range uids {
		if c, ok := p.byUID[uid]; ok {
			out[uid] = c
		}
	}
	return out, nil
}

type stubUsernames struct {
	byName map[string]UsernameMatch
}

func (u stubUsernames) ResolveByUsername(_ context.Context, name string) (UsernameMatch, bool, error) {
	m, ok := u.byName[name]
	return m, ok, nil
}

func (u stubUsernames) BatchByUsernames(_ context.Context, names []string) (map[string]UsernameMatch, error) {
	out := make(map[string]UsernameMatch, len(names))
	for _, n := range names {
		if m, ok := u.byName[n]; ok {
			out[n] = m
		}
	}
	return out, nil
}

type stubPrivacy struct {
	byAcct map[string]InteractionPrivacy
}

func (p stubPrivacy) InteractionPrivacy(_ context.Context, acct string) (InteractionPrivacy, error) {
	return p.byAcct[acct], nil
}

type stubRelations struct {
	blocked map[string]bool // "a->b"
}

func (r stubRelations) BlockRelations(_ context.Context, a, b string, _ int64) (bool, bool, bool, error) {
	return r.blocked[a+"->"+b], r.blocked[b+"->"+a], false, nil
}

type stubFollowing struct {
	edges map[string]int64 // "follower->target": followedAtMillis
}

func (f stubFollowing) IsFollowing(_ context.Context, follower, target string) (bool, error) {
	_, ok := f.edges[follower+"->"+target]
	return ok, nil
}

func (f stubFollowing) IsMutual(_ context.Context, a, b string) (bool, error) {
	_, ab := f.edges[a+"->"+b]
	_, ba := f.edges[b+"->"+a]
	return ab && ba, nil
}

func (f stubFollowing) FollowedSince(_ context.Context, follower, target string) (int64, bool, error) {
	ts, ok := f.edges[follower+"->"+target]
	return ts, ok, nil
}

type stubAssets struct {
	attached []string
	detached []string
}

func (a *stubAssets) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	a.attached = append(a.attached, owner+"|"+purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}
func (a *stubAssets) Mark(context.Context, string, string) error { return nil }
func (a *stubAssets) Detach(_ context.Context, owner, purpose, entity, slot string) error {
	a.detached = append(a.detached, owner+"|"+purpose+"|"+entity+"|"+slot)
	return nil
}

type stubStickers struct {
	allowed map[string]bool // "acct:sticker"
}

func (s stubStickers) StickerAllowed(_ context.Context, acct, stickerID string) (bool, error) {
	return s.allowed[acct+":"+stickerID], nil
}

type stubBadges struct {
	byAcct map[string]OfficialBadge
}

func (b stubBadges) BatchByAccountIDs(_ context.Context, ids []string) (map[string]OfficialBadge, error) {
	out := make(map[string]OfficialBadge, len(ids))
	for _, id := range ids {
		if v, ok := b.byAcct[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

type stubDecorations struct {
	byAcct map[string]EquippedDecorations
}

func (d stubDecorations) BatchEquippedByAccountIDs(_ context.Context, ids []string) (map[string]EquippedDecorations, error) {
	out := make(map[string]EquippedDecorations, len(ids))
	for _, id := range ids {
		if v, ok := d.byAcct[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func setupStoreDB(t *testing.T) (context.Context, datastore.Store) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.comments", Schema())
	return context.Background(), ds
}

func TestWave5_45_PolymorphicTargetsAndLegacyVideoFallback(t *testing.T) {
	ctx, ds := setupStoreDB(t)

	// Seed a legacy pre-Wave-5 video comment without targetType/targetId/rootCommentId/moderationStatus.
	now := int64(1760000000000)
	if err := ds.Collection("video-comments").InsertOne(ctx, datastore.Document{
		"commentId": "legacy-cmt-1",
		"videoUuid": "vid-uuid-1",
		"videoId":   int64(101),
		"floor":     int64(1),
		"accountId": "user-legacy",
		"uid":       int64(5),
		"text":      "legacy comment",
		"upvotes":   int64(2),
		"downvotes": int64(0),
		"createdAt": now - 10000,
		"updatedAt": now - 10000,
	}); err != nil {
		t.Fatal(err)
	}

	// Register only "moment" in comments.targets@1; "video" falls back to videos.resolver@1!
	rec := targets.NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "moment",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			if ref == "m-1" {
				return content.ResolvedTarget{TargetType: "moment", TargetID: "m-1", OwnerAccountID: "author-m", Accessible: true}, true, nil
			}
			if ref == "m-private" {
				return content.ResolvedTarget{TargetType: "moment", TargetID: "m-private", OwnerAccountID: "author-m", Accessible: false}, true, nil
			}
			return content.ResolvedTarget{}, false, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	st := &CommentStore{
		Store:   ds,
		Targets: rec.Seal(),
		Resolver: stubVideoResolver{videos: map[string]ResolvedVideo{
			"101":        {VideoUUID: "vid-uuid-1", VideoID: 101, AuthorAccountID: "owner-v", AuthorUID: 1, Published: true},
			"vid-uuid-1": {VideoUUID: "vid-uuid-1", VideoID: 101, AuthorAccountID: "owner-v", AuthorUID: 1, Published: true},
		}},
	}

	// Video fallback creates floor 2 using legacy sequence key "video-comment:vid-uuid-1".
	vCmt, err := st.Create(ctx, api.CreateInput{VideoRef: "101", AuthorAccountID: "u-1", AuthorUID: 10, Text: "wave5 video comment", Now: now})
	if err != nil || vCmt.Floor != 2 || vCmt.TargetType != "video" || vCmt.TargetID != "vid-uuid-1" {
		t.Fatalf("unexpected video comment: %+v err=%v", vCmt, err)
	}
	// List on video returns BOTH legacy doc and new doc!
	vRows, vTotal, err := st.List(ctx, api.ListQuery{VideoRef: "101", Page: 1, PageSize: 20, SortBy: "floor", SortOrder: "asc"})
	if err != nil || vTotal != 2 || len(vRows) != 2 || vRows[0].CommentID != "legacy-cmt-1" || vRows[1].CommentID != vCmt.CommentID {
		t.Fatalf("expected legacy + new video comments, got total=%d rows=%+v err=%v", vTotal, vRows, err)
	}

	// Moment target uses its own floor sequence "comment:moment:m-1" starting at 1 (no E11000 against videoUuid partial index!).
	m1, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "m-1", AuthorAccountID: "u-1", AuthorUID: 10, Text: "moment c1", Now: now})
	if err != nil || m1.Floor != 1 || m1.TargetType != "moment" || m1.VideoUUID != "" {
		t.Fatalf("unexpected moment comment 1: %+v err=%v", m1, err)
	}
	m2, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "m-1", AuthorAccountID: "u-2", AuthorUID: 20, Text: "moment c2", Now: now + 1})
	if err != nil || m2.Floor != 2 {
		t.Fatalf("unexpected moment comment 2: %+v err=%v", m2, err)
	}

	// Inaccessible target -> ErrTargetInaccessible; unknown target type -> ErrUnsupportedTargetType
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "m-private", AuthorAccountID: "u-1", Text: "no", Now: now}); !errors.Is(err, api.ErrTargetInaccessible) {
		t.Fatalf("expected ErrTargetInaccessible, got %v", err)
	}
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "podcast", TargetRef: "p-1", AuthorAccountID: "u-1", Text: "no", Now: now}); !errors.Is(err, api.ErrUnsupportedTargetType) {
		t.Fatalf("expected ErrUnsupportedTargetType, got %v", err)
	}
}

func TestWave5_46_TwoLevelNestingTombstoneAndThreadTrace(t *testing.T) {
	ctx, ds := setupStoreDB(t)
	now := int64(1760000100000)

	rec := targets.NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "video",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{TargetType: "video", TargetID: ref, LegacyVideoID: 7, OwnerAccountID: "owner-1", OwnerUID: 1, Accessible: true}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	profs := &stubProfiles{byAcct: map[string]ProfileCard{
		"u-1": {AccountID: "u-1", UID: 10, Username: "alice", Nickname: "Alice"},
		"u-2": {AccountID: "u-2", UID: 20, Username: "bob", Nickname: "Bob"},
		"u-3": {AccountID: "u-3", UID: 30, Username: "carol", Nickname: "Carol"},
	}}
	st := &CommentStore{Store: ds, Targets: rec.Seal(), Profiles: profs}

	root, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-nest", AuthorAccountID: "u-1", AuthorUID: 10, Text: "Root comment", Now: now})
	if err != nil || root.Floor != 1 {
		t.Fatalf("create root: %+v err=%v", root, err)
	}
	// Reply R1 directly to root -> floor == 0!
	r1, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-nest", AuthorAccountID: "u-2", AuthorUID: 20, ParentCommentID: root.CommentID, Text: "Reply 1", Now: now + 100})
	if err != nil || r1.Floor != 0 || r1.RootCommentID != root.CommentID || r1.ParentCommentID != root.CommentID || r1.ReplyToAccountID != "u-1" {
		t.Fatalf("unexpected r1: %+v err=%v", r1, err)
	}
	// Reply R2 to R1 -> strictly 2 levels deep (rootCommentId == root, parentCommentId == r1, floor == 0)!
	r2, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-nest", AuthorAccountID: "u-3", AuthorUID: 30, ParentCommentID: r1.CommentID, Text: "Reply 2 to R1", Now: now + 200})
	if err != nil || r2.Floor != 0 || r2.RootCommentID != root.CommentID || r2.ParentCommentID != r1.CommentID || r2.ReplyToAccountID != "u-2" {
		t.Fatalf("unexpected r2: %+v err=%v", r2, err)
	}
	// Reply R3 to R2
	r3, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-nest", AuthorAccountID: "u-1", AuthorUID: 10, ParentCommentID: r2.CommentID, Text: "Reply 3 to R2", Now: now + 300})
	if err != nil || r3.RootCommentID != root.CommentID || r3.ParentCommentID != r2.CommentID {
		t.Fatalf("unexpected r3: %+v err=%v", r3, err)
	}

	// List roots: returns only root (1 total), replyCount == 3, previewReplies hydrated in ONE batched profile call!
	profs.calls = 0
	roots, total, err := st.List(ctx, api.ListQuery{TargetType: "video", TargetRef: "v-nest", Page: 1, PageSize: 20, SortBy: "floor", SortOrder: "asc", PreviewReplies: 2})
	if err != nil || total != 1 || len(roots) != 1 || roots[0].ReplyCount != 3 || len(roots[0].PreviewReplies) != 2 {
		t.Fatalf("unexpected root list: total=%d roots=%+v err=%v", total, roots, err)
	}
	if profs.calls != 1 {
		t.Fatalf("expected 1 batched profile hydration call (zero N+1), got %d", profs.calls)
	}
	if roots[0].PreviewReplies[1].ReplyToUsername != "bob" {
		t.Fatalf("expected replyToUsername hydrated to bob, got %q", roots[0].PreviewReplies[1].ReplyToUsername)
	}

	// Cursor-paginated ListReplies: limit=2 -> page 1 (r1, r2), page 2 (r3)
	p1, nextCur, hasMore, err := st.ListReplies(ctx, api.ReplyListQuery{RootCommentID: root.CommentID, Limit: 2})
	if err != nil || !hasMore || nextCur == nil || nextCur.CommentID == "" || len(p1) != 2 || p1[0].CommentID != r1.CommentID || p1[1].CommentID != r2.CommentID {
		t.Fatalf("unexpected replies page 1: len=%d hasMore=%v cur=%+v err=%v", len(p1), hasMore, nextCur, err)
	}
	p2, nextCur2, hasMore2, err := st.ListReplies(ctx, api.ReplyListQuery{RootCommentID: root.CommentID, AfterCreatedAt: nextCur.CreatedAt, AfterCommentID: nextCur.CommentID, Limit: 2})
	if err != nil || hasMore2 || nextCur2 != nil || len(p2) != 1 || p2[0].CommentID != r3.CommentID {
		t.Fatalf("unexpected replies page 2: len=%d hasMore=%v cur=%+v err=%v", len(p2), hasMore2, nextCur2, err)
	}

	// Thread trace on R2 returns [root, R1, R2, R3]
	trace, err := st.GetThread(ctx, r2.CommentID, "u-1", "")
	if err != nil || trace.RootCommentID != root.CommentID || len(trace.Comments) != 4 {
		t.Fatalf("unexpected thread trace: %+v err=%v", trace, err)
	}
	gotIDs := []string{trace.Comments[0].CommentID, trace.Comments[1].CommentID, trace.Comments[2].CommentID, trace.Comments[3].CommentID}
	wantIDs := []string{root.CommentID, r1.CommentID, r2.CommentID, r3.CommentID}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("thread trace order mismatch: got=%v want=%v", gotIDs, wantIDs)
	}

	// Delete root while replyCount > 0 -> tombstoned in place, snapshot archived!
	if err := st.Delete(ctx, root.CommentID, "u-1", false, now+400); err != nil {
		t.Fatalf("tombstone root delete failed: %v", err)
	}
	var rootDoc commentDoc
	if err := ds.Collection("video-comments").FindOne(ctx, datastore.Eq("commentId", root.CommentID), datastore.FindOneOptions{}, &rootDoc); err != nil {
		t.Fatalf("expected tombstoned root to remain anchored: %v", err)
	}
	if !rootDoc.Tombstoned || rootDoc.Text != "" || rootDoc.Floor != 1 || rootDoc.ReplyCount != 3 {
		t.Fatalf("unexpected tombstoned root doc: %+v", rootDoc)
	}
	var archived commentDoc
	if err := ds.Collection("removed-video-comments").FindOne(ctx, datastore.Eq("commentId", root.CommentID), datastore.FindOneOptions{}, &archived); err != nil || archived.Text != "Root comment" {
		t.Fatalf("expected root snapshot archived in removed-video-comments: %+v err=%v", archived, err)
	}
	// Cannot reply directly to tombstoned root!
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-nest", AuthorAccountID: "u-2", ParentCommentID: root.CommentID, Text: "nope", Now: now + 450}); !errors.Is(err, api.ErrParentTombstoned) {
		t.Fatalf("expected ErrParentTombstoned, got %v", err)
	}

	// Delete all 3 child replies -> replyCount reaches 0 -> empty tombstone automatically cleaned up!
	for _, cid := range []string{r1.CommentID, r2.CommentID, r3.CommentID} {
		if err := st.Delete(ctx, cid, "owner-1", false, now+500); err != nil {
			t.Fatalf("delete reply %s: %v", cid, err)
		}
	}
	remaining, err := ds.Collection("video-comments").Count(ctx, datastore.Eq("commentId", root.CommentID))
	if err != nil || remaining != 0 {
		t.Fatalf("expected empty tombstone cleaned up, remaining=%d err=%v", remaining, err)
	}
}

func TestWave5_47_48_HotScoreAuthorOnlyPinFeatureAndAuthorProjections(t *testing.T) {
	ctx, ds := setupStoreDB(t)
	now := int64(1760000200000)

	rec := targets.NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "video",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{TargetType: "video", TargetID: ref, OwnerAccountID: "owner-1", OwnerUID: 1, Accessible: true}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	st := &CommentStore{Store: ds, Targets: rec.Seal()}

	c1, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-hot", AuthorAccountID: "u-1", AuthorUID: 10, Text: "Normal viewer comment", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-hot", AuthorAccountID: "u-2", AuthorUID: 20, Text: "Soon-to-be-hot comment", Now: now + 1000})
	if err != nil {
		t.Fatal(err)
	}
	cOwner, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-hot", AuthorAccountID: "owner-1", AuthorUID: 1, Text: "Official author note", Now: now + 2000})
	if err != nil {
		t.Fatal(err)
	}
	if !cOwner.IsTargetAuthor || c1.IsTargetAuthor {
		t.Fatalf("unexpected isTargetAuthor flags: owner=%v viewer=%v", cOwner.IsTargetAuthor, c1.IsTargetAuthor)
	}

	// AuthorOnly filter returns ONLY cOwner.
	authorRows, authorTotal, err := st.List(ctx, api.ListQuery{TargetType: "video", TargetRef: "v-hot", Page: 1, PageSize: 20, SortBy: "createdAt", SortOrder: "desc", AuthorOnly: true})
	if err != nil || authorTotal != 1 || len(authorRows) != 1 || authorRows[0].CommentID != cOwner.CommentID {
		t.Fatalf("unexpected authorOnly list: total=%d rows=%+v err=%v", authorTotal, authorRows, err)
	}

	// Owner upvotes c2 -> sets authorLiked=true and boosts hotScore accurately matching richparse.ComputeHotScore!
	voteRes, err := st.Vote(ctx, c2.CommentID, "owner-1", api.VoteUp, now+3000)
	if err != nil || !voteRes.AuthorLiked || voteRes.Upvotes != 1 {
		t.Fatalf("expected authorLiked=true on owner upvote: %+v err=%v", voteRes, err)
	}
	// Owner replies to c2 -> sets authorReplied=true!
	ownerReply, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-hot", AuthorAccountID: "owner-1", AuthorUID: 1, ParentCommentID: c2.CommentID, Text: "Thanks!", Now: now + 4000})
	if err != nil {
		t.Fatal(err)
	}
	var c2Doc commentDoc
	if err := ds.Collection("video-comments").FindOne(ctx, datastore.Eq("commentId", c2.CommentID), datastore.FindOneOptions{}, &c2Doc); err != nil {
		t.Fatal(err)
	}
	wantHot := richparse.ComputeHotScore(1, 0, 1, true, true, c2Doc.CreatedAt)
	if !c2Doc.AuthorLiked || !c2Doc.AuthorReplied || math.Abs(c2Doc.HotScore-wantHot) > 1e-6 {
		t.Fatalf("hotScore/projection mismatch: doc=%+v wantHot=%f", c2Doc, wantHot)
	}

	// Sort by hot -> c2 ranks #1 (before cOwner and c1)!
	hotRows, _, err := st.List(ctx, api.ListQuery{TargetType: "video", TargetRef: "v-hot", Page: 1, PageSize: 20, SortBy: "hot", SortOrder: "desc"})
	if err != nil || len(hotRows) != 3 || hotRows[0].CommentID != c2.CommentID {
		t.Fatalf("expected c2 #1 in hot sort, got %+v err=%v", hotRows, err)
	}

	// Pin c1 -> floats c1 to position 0 even in hot sort!
	if _, err := st.Pin(ctx, c1.CommentID, "u-2", false, now+5000); !errors.Is(err, api.ErrForbidden) {
		t.Fatalf("expected non-owner pin ErrForbidden, got %v", err)
	}
	if _, err := st.Pin(ctx, ownerReply.CommentID, "owner-1", false, now+5000); !errors.Is(err, api.ErrNotRootComment) {
		t.Fatalf("expected child reply pin ErrNotRootComment, got %v", err)
	}
	pinnedC1, err := st.Pin(ctx, c1.CommentID, "owner-1", false, now+5000)
	if err != nil || !pinnedC1.Pinned {
		t.Fatalf("pin c1 failed: %+v err=%v", pinnedC1, err)
	}
	hotRows, _, err = st.List(ctx, api.ListQuery{TargetType: "video", TargetRef: "v-hot", Page: 1, PageSize: 20, SortBy: "hot", SortOrder: "desc"})
	if err != nil || hotRows[0].CommentID != c1.CommentID || !hotRows[0].Pinned {
		t.Fatalf("expected pinned c1 at index 0, got %+v err=%v", hotRows, err)
	}

	// Pinning cOwner atomically unpins c1!
	if _, err := st.Pin(ctx, cOwner.CommentID, "owner-1", false, now+6000); err != nil {
		t.Fatalf("pin cOwner failed: %v", err)
	}
	var c1After commentDoc
	if err := ds.Collection("video-comments").FindOne(ctx, datastore.Eq("commentId", c1.CommentID), datastore.FindOneOptions{}, &c1After); err != nil || c1After.Pinned {
		t.Fatalf("expected c1 atomically unpinned, got %+v err=%v", c1After, err)
	}

	// Feature / Unfeature
	feat, err := st.Feature(ctx, c2.CommentID, "admin-1", true, now+6500)
	if err != nil || !feat.Featured {
		t.Fatalf("admin feature failed: %+v err=%v", feat, err)
	}
	if err := st.Unfeature(ctx, c2.CommentID, "owner-1", false, now+6600); err != nil {
		t.Fatalf("owner unfeature failed: %v", err)
	}

	// Owner removes vote -> authorLiked cleared; owner deletes reply -> authorReplied cleared!
	if err := st.RemoveVote(ctx, c2.CommentID, "owner-1"); err != nil {
		t.Fatal(err)
	}
	if err := st.Delete(ctx, ownerReply.CommentID, "owner-1", false, now+7000); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection("video-comments").FindOne(ctx, datastore.Eq("commentId", c2.CommentID), datastore.FindOneOptions{}, &c2Doc); err != nil {
		t.Fatal(err)
	}
	if c2Doc.AuthorLiked || c2Doc.AuthorReplied || c2Doc.ReplyCount != 0 {
		t.Fatalf("expected authorLiked=false authorReplied=false replyCount=0, got %+v", c2Doc)
	}
}

func TestWave5_49_RichMediaImagesStickersTimestampsMentionsAndPrivacy(t *testing.T) {
	ctx, ds := setupStoreDB(t)
	now := int64(1760000300000)

	rec := targets.NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "video",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{
				TargetType:      "video",
				TargetID:        ref,
				OwnerAccountID:  "owner-1",
				Accessible:      true,
				DurationSeconds: 180,
			}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	assets := &stubAssets{}
	follow := stubFollowing{edges: map[string]int64{
		"author-1->u-follow": now - 1000,
		"author-1->u-mutual": now - 1000,
		"u-mutual->author-1": now - 1000,
	}}
	st := &CommentStore{
		Store:   ds,
		Targets: rec.Seal(),
		Profiles: &stubProfiles{
			byAcct: map[string]ProfileCard{"author-1": {AccountID: "author-1", UID: 100, Username: "author1"}},
			byUID:  map[int64]ProfileCard{205: {AccountID: "u-explicit", UID: 205, Username: "explicit"}},
		},
		UsernameLookup: stubUsernames{byName: map[string]UsernameMatch{
			"everyone": {AccountID: "u-all", UID: 201, Username: "everyone"},
			"follower": {AccountID: "u-follow", UID: 202, Username: "follower"},
			"mutual":   {AccountID: "u-mutual", UID: 203, Username: "mutual"},
			"nobody":   {AccountID: "u-none", UID: 204, Username: "nobody"},
			"blocked":  {AccountID: "u-blocked", UID: 206, Username: "blocked"},
			"author1":  {AccountID: "author-1", UID: 100, Username: "author1"},
		}},
		InteractionPrivacy: stubPrivacy{byAcct: map[string]InteractionPrivacy{
			"u-all":      {AllowMention: "everyone"},
			"u-follow":   {AllowMention: "followers"},
			"u-mutual":   {AllowMention: "mutual"},
			"u-none":     {AllowMention: "none"},
			"u-explicit": {AllowMention: "followers"}, // author-1 does NOT follow u-explicit -> dropped!
		}},
		Relations: stubRelations{blocked: map[string]bool{"u-blocked->author-1": true}},
		Following: follow,
		Mutual:    follow,
		AssetRefs: assets,
		Stickers:  stubStickers{allowed: map[string]bool{"author-1:stk-ok": true}},
	}

	// Unauthorized sticker -> ErrInvalidSticker
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "video", TargetRef: "v-rich", AuthorAccountID: "author-1", AuthorUID: 100, StickerID: "stk-vip", Now: now}); !errors.Is(err, api.ErrInvalidSticker) {
		t.Fatalf("expected ErrInvalidSticker, got %v", err)
	}

	// Sticker-only + rich text with images, timestamps (01:30 valid, 05:00 > 180s dropped), mentions
	cmt, err := st.Create(ctx, api.CreateInput{
		TargetType:      "video",
		TargetRef:       "v-rich",
		AuthorAccountID: "author-1",
		AuthorUID:       100,
		Text:            "Look at 01:30 and 05:00 @everyone @follower @mutual @nobody @blocked @author1",
		Images:          []string{"img-key-1", "img-key-2"},
		StickerID:       "stk-ok",
		MentionUIDs:     []int64{205},
		Now:             now,
	})
	if err != nil {
		t.Fatalf("create rich comment: %v", err)
	}
	if len(cmt.Timestamps) != 1 || cmt.Timestamps[0].Raw != "01:30" || cmt.Timestamps[0].Seconds != 90 {
		t.Fatalf("unexpected timestamps: %+v", cmt.Timestamps)
	}
	wantMentions := []string{"u-all", "u-follow", "u-mutual"}
	if !slices.Equal(cmt.MentionAccountIDs, wantMentions) {
		t.Fatalf("mention privacy mismatch: got=%v want=%v", cmt.MentionAccountIDs, wantMentions)
	}
	if len(assets.attached) != 2 {
		t.Fatalf("expected 2 transactional asset attachments, got %v", assets.attached)
	}

	// AssetReader scans active comment images accurately
	var scanned []media.Use
	if err := NewAssetReader(ds).AssetUses(ctx, 16, func(p media.Page) error {
		scanned = append(scanned, p.Uses...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(scanned) != 2 || scanned[0].Entity != "comment/"+cmt.CommentID || scanned[0].Slot != "image/0" || scanned[0].Fingerprint != media.Fingerprint("img-key-1") {
		t.Fatalf("unexpected asset uses scan: %+v", scanned)
	}

	// Deleting comment detaches both images
	if err := st.Delete(ctx, cmt.CommentID, "author-1", false, now+1000); err != nil {
		t.Fatal(err)
	}
	if len(assets.detached) != 2 {
		t.Fatalf("expected 2 detached asset references, got %v", assets.detached)
	}
}

func TestWave5_50_AdmissionPoliciesAndPreModeration(t *testing.T) {
	ctx, ds := setupStoreDB(t)
	now := int64(1760000400000)

	policies := map[string]content.CommentPolicy{
		"w-closed": {Mode: api.PolicyClosed},
		"w-follow": {Mode: api.PolicyFollowersOnly},
		"w-days":   {Mode: api.PolicyFollowersMinDays, MinFollowDays: 7},
		"w-premod": {Mode: api.PolicyPreModeration},
	}
	rec := targets.NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "moment",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			p, ok := policies[ref]
			if !ok {
				return content.ResolvedTarget{}, false, nil
			}
			return content.ResolvedTarget{TargetType: "moment", TargetID: ref, OwnerAccountID: "owner-1", OwnerUID: 1, Accessible: true, Policy: p}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	follow := stubFollowing{edges: map[string]int64{
		"u-new-follower->owner-1": now - 3*millisPerDay,
		"u-old-follower->owner-1": now - 10*millisPerDay,
	}}
	st := &CommentStore{Store: ds, Targets: rec.Seal(), Following: follow, Mutual: follow}

	// 1. closed: viewer rejected, owner bypasses!
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-closed", AuthorAccountID: "u-old-follower", Text: "hi", Now: now}); !errors.Is(err, api.ErrCommentsClosed) {
		t.Fatalf("expected ErrCommentsClosed, got %v", err)
	}
	if c, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-closed", AuthorAccountID: "owner-1", Text: "owner note", Now: now}); err != nil || c.ModerationStatus != api.ModerationApproved {
		t.Fatalf("owner should bypass closed policy: %+v err=%v", c, err)
	}

	// 2. followers_only: stranger rejected, follower allowed!
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-follow", AuthorAccountID: "u-stranger", Text: "hi", Now: now}); !errors.Is(err, api.ErrFollowersOnly) {
		t.Fatalf("expected ErrFollowersOnly, got %v", err)
	}
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-follow", AuthorAccountID: "u-new-follower", Text: "hi", Now: now}); err != nil {
		t.Fatalf("follower should be allowed: %v", err)
	}

	// 3. followers_min_days (7 days): 3-day follower rejected with RequiredDays=7, 10-day follower allowed!
	_, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-days", AuthorAccountID: "u-new-follower", Text: "hi", Now: now})
	var fdErr *api.FollowDurationError
	if !errors.As(err, &fdErr) || fdErr.RequiredDays != 7 {
		t.Fatalf("expected FollowDurationError(7), got %v", err)
	}
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-days", AuthorAccountID: "u-old-follower", Text: "hi", Now: now}); err != nil {
		t.Fatalf("10-day follower should be allowed: %v", err)
	}

	// 4. pre_moderation: owner root is immediately approved; viewer reply starts pending (replyCount stays 0 until approved!).
	root, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-premod", AuthorAccountID: "owner-1", AuthorUID: 1, Text: "Discussion", Now: now})
	if err != nil || root.ModerationStatus != api.ModerationApproved {
		t.Fatalf("owner root under pre_moderation: %+v err=%v", root, err)
	}
	pendRoot, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-premod", AuthorAccountID: "u-stranger", AuthorUID: 50, Text: "Pending root", Now: now + 100})
	if err != nil || pendRoot.ModerationStatus != api.ModerationPending {
		t.Fatalf("expected pending root, got %+v err=%v", pendRoot, err)
	}
	pendReply, err := st.Create(ctx, api.CreateInput{TargetType: "moment", TargetRef: "w-premod", AuthorAccountID: "u-stranger", AuthorUID: 50, ParentCommentID: root.CommentID, Text: "Pending reply", Now: now + 200})
	if err != nil || pendReply.ModerationStatus != api.ModerationPending {
		t.Fatalf("expected pending reply, got %+v err=%v", pendReply, err)
	}

	// Other viewer only sees approved root (1 total), NOT pending root; sender sees own pending root (2 total)!
	otherRows, otherTotal, err := st.List(ctx, api.ListQuery{TargetType: "moment", TargetRef: "w-premod", ViewerAccountID: "u-other", Page: 1, PageSize: 20, SortBy: "floor", SortOrder: "asc"})
	if err != nil || otherTotal != 1 || len(otherRows) != 1 || otherRows[0].ReplyCount != 0 {
		t.Fatalf("other viewer list unexpected: total=%d rows=%+v err=%v", otherTotal, otherRows, err)
	}
	senderRows, senderTotal, err := st.List(ctx, api.ListQuery{TargetType: "moment", TargetRef: "w-premod", ViewerAccountID: "u-stranger", Page: 1, PageSize: 20, SortBy: "floor", SortOrder: "asc"})
	if err != nil || senderTotal != 2 || len(senderRows) != 2 {
		t.Fatalf("sender should see own pending root: total=%d rows=%+v err=%v", senderTotal, senderRows, err)
	}

	// Pending list requires owner or admin
	if _, _, err := st.ListPending(ctx, api.PendingListQuery{TargetType: "moment", TargetRef: "w-premod", ActorAccountID: "u-stranger", Page: 1, PageSize: 20}); !errors.Is(err, api.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-owner ListPending, got %v", err)
	}
	pendList, pendTotal, err := st.ListPending(ctx, api.PendingListQuery{TargetType: "moment", TargetRef: "w-premod", ActorAccountID: "owner-1", Page: 1, PageSize: 20})
	if err != nil || pendTotal != 2 || len(pendList) != 2 {
		t.Fatalf("expected 2 pending items, got total=%d len=%d err=%v", pendTotal, len(pendList), err)
	}

	// Approve pending reply -> flips to approved AND increments root's replyCount to 1!
	approvedReply, err := st.Approve(ctx, pendReply.CommentID, "owner-1", false, now+300)
	if err != nil || approvedReply.ModerationStatus != api.ModerationApproved {
		t.Fatalf("approve reply failed: %+v err=%v", approvedReply, err)
	}
	var rootAfter commentDoc
	if err := ds.Collection("video-comments").FindOne(ctx, datastore.Eq("commentId", root.CommentID), datastore.FindOneOptions{}, &rootAfter); err != nil || rootAfter.ReplyCount != 1 {
		t.Fatalf("expected root replyCount == 1 after reply approval, got %+v err=%v", rootAfter, err)
	}
	// Approving again -> ErrNotPending
	if _, err := st.Approve(ctx, pendReply.CommentID, "owner-1", false, now+350); !errors.Is(err, api.ErrNotPending) {
		t.Fatalf("expected ErrNotPending on second approve, got %v", err)
	}

	// Reject pending root -> marked rejected & archived in removed-video-comments
	if err := st.Reject(ctx, pendRoot.CommentID, "owner-1", false, now+400); err != nil {
		t.Fatalf("reject pending root failed: %v", err)
	}
	var rejArchived commentDoc
	if err := ds.Collection("removed-video-comments").FindOne(ctx, datastore.Eq("commentId", pendRoot.CommentID), datastore.FindOneOptions{}, &rejArchived); err != nil || rejArchived.ModerationStatus != api.ModerationRejected {
		t.Fatalf("expected rejected comment archived: %+v err=%v", rejArchived, err)
	}
}

func TestWave5_51_ArticleParagraphAnnotationsAndExtras(t *testing.T) {
	ctx, ds := setupStoreDB(t)
	now := int64(1760000500000)

	validParas := map[string]bool{"p-intro": true, "p-body": true}
	rec := targets.NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "article",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{
				TargetType:      "article",
				TargetID:        ref,
				OwnerAccountID:  "author-art",
				Accessible:      true,
				ParagraphExists: func(h string) bool { return validParas[h] },
			}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	st := &CommentStore{
		Store:       ds,
		Targets:     rec.Seal(),
		Badges:      stubBadges{byAcct: map[string]OfficialBadge{"u-1": {Tier: "creator_yellow", Title: "Animator", Category: "art"}}},
		Decorations: stubDecorations{byAcct: map[string]EquippedDecorations{"u-1": {AvatarFrame: "frame-gold", CommentBubble: "bubble-sakura"}}},
	}

	// Invalid paragraph anchor rejected
	if _, err := st.Create(ctx, api.CreateInput{TargetType: "article", TargetRef: "art-1", AuthorAccountID: "u-1", Text: "bad", ParagraphHash: "p-missing", Now: now}); !errors.Is(err, api.ErrInvalidParagraphAnchor) {
		t.Fatalf("expected ErrInvalidParagraphAnchor, got %v", err)
	}

	// Create annotations on p-intro (1 root + 1 reply inheriting hash) and p-body (1 root)
	cIntro, err := st.Create(ctx, api.CreateInput{
		TargetType: "article", TargetRef: "art-1", AuthorAccountID: "u-1", AuthorUID: 10,
		Text: "Great intro!", ParagraphHash: "p-intro",
		IPRegion: &api.IPRegion{CountryCode: "CN", RegionName: "Shanghai"},
		Now:      now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cIntro.OfficialBadge == nil || cIntro.OfficialBadge.Tier != "creator_yellow" ||
		cIntro.EquippedDecorations == nil || cIntro.EquippedDecorations.CommentBubble != "bubble-sakura" ||
		cIntro.IPRegion == nil || cIntro.IPRegion.RegionName != "Shanghai" {
		t.Fatalf("expected badge/decoration/ipRegion hydrated, got %+v", cIntro)
	}
	rIntro, err := st.Create(ctx, api.CreateInput{
		TargetType: "article", TargetRef: "art-1", AuthorAccountID: "u-2", AuthorUID: 20,
		ParentCommentID: cIntro.CommentID, Text: "Agreed!", Now: now + 100,
	})
	if err != nil || rIntro.ParagraphHash != "p-intro" {
		t.Fatalf("expected reply to inherit p-intro, got %+v err=%v", rIntro, err)
	}
	if _, err := st.Create(ctx, api.CreateInput{
		TargetType: "article", TargetRef: "art-1", AuthorAccountID: "u-2", AuthorUID: 20,
		Text: "Nice detail", ParagraphHash: "p-body", Now: now + 200,
	}); err != nil {
		t.Fatal(err)
	}

	// Filter List by paragraphHash=p-intro returns ONLY cIntro (not p-body)!
	introList, introTotal, err := st.List(ctx, api.ListQuery{TargetType: "article", TargetRef: "art-1", ParagraphHash: "p-intro", Page: 1, PageSize: 20, SortBy: "createdAt", SortOrder: "desc"})
	if err != nil || introTotal != 1 || len(introList) != 1 || introList[0].CommentID != cIntro.CommentID {
		t.Fatalf("unexpected paragraph-filtered list: total=%d rows=%+v err=%v", introTotal, introList, err)
	}

	// ParagraphCounts returns p-intro: 2 (root + reply), p-body: 1
	counts, err := st.ParagraphCounts(ctx, "article", "art-1", "u-1", "")
	if err != nil || counts.Counts["p-intro"] != 2 || counts.Counts["p-body"] != 1 {
		t.Fatalf("unexpected paragraph counts: %+v err=%v", counts, err)
	}

	// Vote + Data Export (comments-export.json) includes user's comments and votes!
	if _, err := st.Vote(ctx, rIntro.CommentID, "u-1", api.VoteUp, now+300); err != nil {
		t.Fatal(err)
	}
	raw, err := ExportAccountData(ctx, ds, "u-1")
	if err != nil {
		t.Fatalf("ExportAccountData: %v", err)
	}
	var exported struct {
		Comments []struct {
			CommentID     string `json:"commentId"`
			ParagraphHash string `json:"paragraphHash"`
		} `json:"comments"`
		Votes []struct {
			CommentID string `json:"commentId"`
			Direction string `json:"direction"`
		} `json:"votes"`
	}
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatalf("unmarshal export JSON: %v (%s)", err, raw)
	}
	if len(exported.Comments) != 1 || exported.Comments[0].CommentID != cIntro.CommentID || exported.Comments[0].ParagraphHash != "p-intro" ||
		len(exported.Votes) != 1 || exported.Votes[0].CommentID != rIntro.CommentID || exported.Votes[0].Direction != api.VoteUp {
		t.Fatalf("unexpected export payload: %s", raw)
	}
}

func TestBatchedPreviewRepliesAndConcurrentAtomicReplyVoteCounters(t *testing.T) {
	ctx, ds := setupStoreDB(t)
	st := &CommentStore{
		Store: ds,
		Resolver: stubVideoResolver{videos: map[string]ResolvedVideo{
			"v-batch": {VideoUUID: "0194a1b0-0000-7000-8000-000000000777", VideoID: 777, AuthorAccountID: "owner-1", AuthorUID: 1, Published: true},
		}},
	}
	now := int64(1780000000000)

	// Create 6 root comments, then fire concurrent replies and concurrent votes across goroutines.
	roots := make([]api.Comment, 6)
	for i := range roots {
		root, err := st.Create(ctx, api.CreateInput{
			TargetType:      "video",
			TargetRef:       "v-batch",
			AuthorAccountID: fmt.Sprintf("root-author-%d", i),
			AuthorUID:       int64(100 + i),
			Text:            fmt.Sprintf("Root comment #%d", i),
			Now:             now + int64(i*10),
		})
		if err != nil {
			t.Fatalf("Create root %d: %v", i, err)
		}
		roots[i] = root
	}

	// Fire 12 concurrent replies + 12 concurrent upvotes + 5 concurrent downvotes against roots[0]!
	const (
		replyWorkers = 12
		upWorkers    = 12
		downWorkers  = 5
	)
	var wg sync.WaitGroup
	for i := 0; i < replyWorkers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if _, rErr := st.Create(ctx, api.CreateInput{
				TargetType:      "video",
				TargetRef:       "v-batch",
				ParentCommentID: roots[0].CommentID,
				AuthorAccountID: fmt.Sprintf("replier-%d", idx),
				AuthorUID:       int64(500 + idx),
				Text:            fmt.Sprintf("Concurrent reply %d", idx),
				Now:             now + 1000 + int64(idx),
			}); rErr != nil {
				t.Errorf("concurrent reply %d: %v", idx, rErr)
			}
		}(i)
	}
	for i := 0; i < upWorkers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if _, vErr := st.Vote(ctx, roots[0].CommentID, fmt.Sprintf("upvoter-%d", idx), api.VoteUp, now+2000+int64(idx)); vErr != nil {
				t.Errorf("concurrent upvote %d: %v", idx, vErr)
			}
		}(i)
	}
	for i := 0; i < downWorkers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if _, vErr := st.Vote(ctx, roots[0].CommentID, fmt.Sprintf("downvoter-%d", idx), api.VoteDown, now+3000+int64(idx)); vErr != nil {
				t.Errorf("concurrent downvote %d: %v", idx, vErr)
			}
		}(i)
	}
	wg.Wait()

	// Also add 2 replies each to roots[1..5] so batched preview replies across multiple roots on a page are verified.
	for i := 1; i < len(roots); i++ {
		for r := 0; r < 2; r++ {
			if _, err := st.Create(ctx, api.CreateInput{
				TargetType:      "video",
				TargetRef:       "v-batch",
				ParentCommentID: roots[i].CommentID,
				AuthorAccountID: fmt.Sprintf("sub-u-%d-%d", i, r),
				AuthorUID:       int64(800 + i*10 + r),
				Text:            fmt.Sprintf("Root %d preview reply %d", i, r),
				Now:             now + 5000 + int64(i*100+r),
			}); err != nil {
				t.Fatal(err)
			}
		}
	}

	listed, total, err := st.List(ctx, api.ListQuery{
		TargetType:     "video",
		TargetRef:      "v-batch",
		Page:           1,
		PageSize:       20,
		SortBy:         "floor",
		SortOrder:      "asc",
		PreviewReplies: 3,
	})
	if err != nil || total != 6 || len(listed) != 6 {
		t.Fatalf("List failed: total=%d len=%d err=%v", total, len(listed), err)
	}
	if listed[0].ReplyCount != replyWorkers || listed[0].Upvotes != upWorkers || listed[0].Downvotes != downWorkers {
		t.Fatalf("lost atomic counter updates on roots[0]: got replies=%d up=%d down=%d, want %d/%d/%d",
			listed[0].ReplyCount, listed[0].Upvotes, listed[0].Downvotes, replyWorkers, upWorkers, downWorkers)
	}
	if len(listed[0].PreviewReplies) != 3 {
		t.Fatalf("expected 3 preview replies on roots[0], got %d", len(listed[0].PreviewReplies))
	}
	for i := 1; i < len(listed); i++ {
		if listed[i].ReplyCount != 2 || len(listed[i].PreviewReplies) != 2 {
			t.Fatalf("root[%d] batched preview replies mismatch: count=%d previews=%+v", i, listed[i].ReplyCount, listed[i].PreviewReplies)
		}
	}
}

func TestBlockIdAnnotationsSageExcludeAnnotationsAndCommitHook(t *testing.T) {
	ctx, ds := setupStoreDB(t)
	now := int64(1781000000000)

	validBlocks := map[string]bool{"blk_intro": true, "blk_math": true}
	var events []content.CommentCommitEvent
	var mu sync.Mutex

	rec := targets.NewTargets()
	if err := rec.AddTargetResolver(content.TargetResolver{
		TargetType: "article",
		Resolve: func(_ context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			return content.ResolvedTarget{
				TargetType:     "article",
				TargetID:       ref,
				OwnerAccountID: "author-1",
				OwnerUID:       1,
				Accessible:     true,
				BlockExists:    func(bid string) bool { return validBlocks[bid] },
				OnCommentCommitted: func(_ context.Context, ev content.CommentCommitEvent) {
					mu.Lock()
					defer mu.Unlock()
					events = append(events, ev)
				},
			}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	st := &CommentStore{Store: ds, Targets: rec.Seal()}

	// Unknown blockId rejected.
	if _, err := st.Create(ctx, api.CreateInput{
		TargetType: "article", TargetRef: "art-blk", AuthorAccountID: "u-1", AuthorUID: 10,
		Text: "missing block", BlockID: "blk_404", Now: now,
	}); !errors.Is(err, api.ErrInvalidParagraphAnchor) {
		t.Fatalf("expected ErrInvalidParagraphAnchor for unknown blockId, got %v", err)
	}

	// 1. Margin annotation with blockId + quoteExcerpt.
	ann, err := st.Create(ctx, api.CreateInput{
		TargetType: "article", TargetRef: "art-blk", AuthorAccountID: "u-1", AuthorUID: 10,
		Text: "This formula derivation is clean", BlockID: "blk_math", QuoteExcerpt: "E = mc^2", Now: now + 10,
	})
	if err != nil || ann.BlockID != "blk_math" || ann.QuoteExcerpt != "E = mc^2" {
		t.Fatalf("unexpected margin annotation: %+v err=%v", ann, err)
	}
	// Child reply inherits parent blockId.
	annReply, err := st.Create(ctx, api.CreateInput{
		TargetType: "article", TargetRef: "art-blk", AuthorAccountID: "u-2", AuthorUID: 20,
		ParentCommentID: ann.CommentID, Text: "Second this!", Now: now + 20,
	})
	if err != nil || annReply.BlockID != "blk_math" {
		t.Fatalf("expected reply to inherit blockId=blk_math, got %+v err=%v", annReply, err)
	}

	// 2. Main-floor Sage reply.
	mainSage, err := st.Create(ctx, api.CreateInput{
		TargetType: "article", TargetRef: "art-blk", AuthorAccountID: "u-3", AuthorUID: 30,
		Text: "Polite note without bumping", Sage: true, Now: now + 30,
	})
	if err != nil || !mainSage.Sage {
		t.Fatalf("expected sage=true comment, got %+v err=%v", mainSage, err)
	}

	// ExcludeAnnotations returns ONLY mainSage; BlockID=blk_math returns ONLY ann.
	mainList, mainTotal, err := st.List(ctx, api.ListQuery{
		TargetType: "article", TargetRef: "art-blk", ExcludeAnnotations: true,
		Page: 1, PageSize: 20, SortBy: "createdAt", SortOrder: "desc",
	})
	if err != nil || mainTotal != 1 || len(mainList) != 1 || mainList[0].CommentID != mainSage.CommentID {
		t.Fatalf("ExcludeAnnotations mismatch: total=%d rows=%+v err=%v", mainTotal, mainList, err)
	}
	blkList, blkTotal, err := st.List(ctx, api.ListQuery{
		TargetType: "article", TargetRef: "art-blk", BlockID: "blk_math",
		Page: 1, PageSize: 20, SortBy: "createdAt", SortOrder: "desc",
	})
	if err != nil || blkTotal != 1 || len(blkList) != 1 || blkList[0].CommentID != ann.CommentID {
		t.Fatalf("BlockID list mismatch: total=%d rows=%+v err=%v", blkTotal, blkList, err)
	}

	// BlockCounts aggregates root + reply under blk_math == 2.
	bc, err := st.BlockCounts(ctx, "article", "art-blk", "u-1", "")
	if err != nil || bc.Counts["blk_math"] != 2 {
		t.Fatalf("unexpected BlockCounts: %+v err=%v", bc, err)
	}

	// Delete mainSage -> emits delta=-1 event.
	if err := st.Delete(ctx, mainSage.CommentID, "u-3", false, now+40); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 4 || events[2].Sage != true || events[2].Delta != 1 || events[3].Delta != -1 {
		t.Fatalf("unexpected commit events: %+v", events)
	}
}
