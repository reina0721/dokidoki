package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/heatmap"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/identifier"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type spySearch struct {
	published []int64
	deleted   []int64
}

func (s *spySearch) Enabled() bool { return true }
func (s *spySearch) Publish(_ context.Context, p SearchProjection) error {
	s.published = append(s.published, p.VideoID)
	return nil
}
func (s *spySearch) Delete(_ context.Context, id int64) error {
	s.deleted = append(s.deleted, id)
	return nil
}

type fixedClock struct{ now time.Time }

func (c *fixedClock) Now() time.Time { return c.now }

func newTestVideoStore(t *testing.T) (context.Context, *VideoStore, *spySearch, *fixedClock, datastore.Store) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.videos", Schema())
	search := &spySearch{}
	clk := &fixedClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	st := &VideoStore{
		Store:      ds,
		Clock:      clk,
		Index:      search,
		JumpPolicy: identifier.NewJumpTable(),
	}
	return context.Background(), st, search, clk, ds
}

func TestVideosDraftSubmitAndScheduledPublishLifecycle(t *testing.T) {
	ctx, st, search, clk, _ := newTestVideoStore(t)
	now := clk.now.UnixMilli()

	// 1. Save as private draft with no parts -> hidden from ListPending & ListPublished.
	draft, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID: "acct-author",
		AuthorUID:       1001,
		SaveAsDraft:     true,
		Title:           "WIP Draft",
		Now:             now,
	})
	if err != nil {
		t.Fatalf("CreateDraft saveAsDraft: %v", err)
	}
	if draft.Status != api.StatusDraft || draft.VideoID != 0 {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if pending, total, err := st.ListPending(ctx, 1, 20); err != nil || total != 0 || len(pending) != 0 {
		t.Fatalf("draft must never enter ListPending: total=%d err=%v", total, err)
	}
	if _, err := st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: draft.VideoUUID, Now: now}); !errors.Is(err, api.ErrInvalidState) {
		t.Fatalf("approving unsubmitted draft must fail with ErrInvalidState, got %v", err)
	}

	// 2. Submitting incomplete draft fails until parts & duration are added.
	if _, err := st.SubmitDraft(ctx, draft.VideoUUID, "acct-author", now+1000); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("incomplete submit must fail with ErrInvalidInput, got %v", err)
	}
	dur := 90.0
	parts := []api.VideoPart{{PartID: 1, Title: "Main", Link: "stream-main", Duration: 90}}
	if _, err := st.UpdateVideo(ctx, api.UpdateVideoInput{
		VideoUUID:      draft.VideoUUID,
		ActorAccountID: "acct-author",
		Duration:       &dur,
		Parts:          &parts,
		Now:            now + 2000,
	}); err != nil {
		t.Fatalf("UpdateVideo: %v", err)
	}

	// 3. Submit draft -> pending, then schedule for +1h, then admin approve -> scheduled (hidden from public & ES!).
	submitted, err := st.SubmitDraft(ctx, draft.VideoUUID, "acct-author", now+3000)
	if err != nil || submitted.Status != api.StatusPending {
		t.Fatalf("SubmitDraft: %+v err=%v", submitted, err)
	}
	schedAt := clk.now.Add(time.Hour).UnixMilli()
	if _, err := st.SchedulePublish(ctx, draft.VideoUUID, "acct-author", schedAt, now+4000); err != nil {
		t.Fatalf("SchedulePublish: %v", err)
	}
	approved, err := st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: draft.VideoUUID, EditorID: "admin-1", Now: now + 5000})
	if err != nil {
		t.Fatalf("ApproveDraft scheduled: %v", err)
	}
	if approved.Status != api.StatusScheduled || approved.VideoID <= 0 {
		t.Fatalf("expected scheduled status with videoId, got %+v", approved)
	}
	if len(search.published) != 0 {
		t.Fatalf("scheduled video must NOT be indexed in ES yet: %v", search.published)
	}
	if pub, total, err := st.ListPublished(ctx, api.ListQuery{Page: 1, PageSize: 20, Now: now + 5000}); err != nil || total != 0 || len(pub) != 0 {
		t.Fatalf("scheduled video must NOT appear in ListPublished: total=%d err=%v", total, err)
	}

	// 4. Sweep before due does nothing; sweep at due time promotes atomically & indexes to ES.
	if n, err := st.PublishDueScheduled(ctx, schedAt-1000); err != nil || n != 0 {
		t.Fatalf("early sweep promoted %d err=%v", n, err)
	}
	if n, err := st.PublishDueScheduled(ctx, schedAt); err != nil || n != 1 {
		t.Fatalf("due sweep promoted %d want 1 err=%v", n, err)
	}
	if len(search.published) != 1 || search.published[0] != approved.VideoID {
		t.Fatalf("expected ES index publish on scheduled release, got %v", search.published)
	}
	if pub, total, err := st.ListPublished(ctx, api.ListQuery{Page: 1, PageSize: 20, Now: schedAt}); err != nil || total != 1 || len(pub) != 1 {
		t.Fatalf("promoted video missing from ListPublished: total=%d err=%v", total, err)
	}

	// 5. CancelSchedule on a scheduled video transitions it safely back to draft.
	d2, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID:    "acct-author",
		AuthorUID:          1001,
		Title:              "Cancel Schedule Test",
		Duration:           30,
		Parts:              []api.VideoPart{{PartID: 1, Title: "P1", Link: "s1", Duration: 30}},
		ScheduledPublishAt: schedAt + 3600_000,
		Now:                now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: d2.VideoUUID, Now: now + 100}); err != nil {
		t.Fatal(err)
	}
	canceled, err := st.CancelSchedule(ctx, d2.VideoUUID, "acct-author", now+200)
	if err != nil || canceled.Status != api.StatusDraft || canceled.ScheduledPublishAt != 0 {
		t.Fatalf("CancelSchedule unexpected result: %+v err=%v", canceled, err)
	}
}

func TestVideosVisibilityUnlockPasswordAndSearchIsolation(t *testing.T) {
	ctx, st, search, clk, _ := newTestVideoStore(t)
	now := clk.now.UnixMilli()

	createAndApprove := func(title, vis, pw string) api.Video {
		t.Helper()
		v, err := st.CreateDraft(ctx, api.CreateDraftInput{
			AuthorAccountID: "acct-a",
			AuthorUID:       10,
			Title:           title,
			Visibility:      vis,
			Password:        pw,
			AgeRating:       "mature",
			CommentPolicy:   &api.CommentPolicy{Mode: api.CommentPolicyFollowersMinDays, MinFollowDays: 7},
			IPRegion:        &api.IPRegion{CountryCode: "JP", RegionName: "Tokyo"},
			Duration:        60,
			Parts:           []api.VideoPart{{PartID: 1, Title: "P1", Link: "link-1", Duration: 60}},
			Now:             now,
		})
		if err != nil {
			t.Fatalf("create %s: %v", title, err)
		}
		pub, err := st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: v.VideoUUID, Now: now + 10})
		if err != nil {
			t.Fatalf("approve %s: %v", title, err)
		}
		return pub
	}

	vPub := createAndApprove("Public Video", api.VisibilityPublic, "")
	_ = createAndApprove("Followers Video", api.VisibilityFollowersOnly, "")
	_ = createAndApprove("Unlisted Video", api.VisibilityUnlisted, "")
	vPw := createAndApprove("Password Video", api.VisibilityPassword, "secret1234")
	_ = createAndApprove("Private Video", api.VisibilityPrivate, "")

	// Public listing & ES search index MUST contain ONLY the public video!
	rows, total, err := st.ListPublished(ctx, api.ListQuery{Page: 1, PageSize: 20, Now: now + 100})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].VideoUUID != vPub.VideoUUID {
		t.Fatalf("public listing leaked non-public videos: total=%d rows=%+v err=%v", total, rows, err)
	}
	if len(search.published) != 1 || search.published[0] != vPub.VideoID {
		t.Fatalf("ES index leaked non-public videos: %v", search.published)
	}

	// Wrong password fails; right password issues valid HMAC unlock token.
	if _, err := st.UnlockWithPassword(ctx, vPw.VideoUUID, "wrong", now+200); !errors.Is(err, api.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}
	tok, err := st.UnlockWithPassword(ctx, vPw.VideoUUID, "secret1234", now+200)
	if err != nil || tok.AccessToken == "" {
		t.Fatalf("UnlockWithPassword failed: %+v err=%v", tok, err)
	}
	if ok, err := st.VerifyUnlockToken(ctx, vPw.VideoUUID, tok.AccessToken); err != nil || !ok {
		t.Fatalf("VerifyUnlockToken failed: ok=%v err=%v", ok, err)
	}
	if ok, _ := st.VerifyUnlockToken(ctx, vPub.VideoUUID, tok.AccessToken); ok {
		t.Fatal("token for vPw must NOT verify for vPub")
	}

	// Rotating password invalidates previously issued tokens.
	newPW := "newSecret999"
	if _, err := st.UpdateVideo(ctx, api.UpdateVideoInput{
		VideoUUID:      vPw.VideoUUID,
		ActorAccountID: "acct-a",
		Password:       &newPW,
		Now:            now + 300,
	}); err != nil {
		t.Fatalf("rotate password: %v", err)
	}
	if ok, _ := st.VerifyUnlockToken(ctx, vPw.VideoUUID, tok.AccessToken); ok {
		t.Fatal("old unlock token must be invalid after password rotation")
	}

	// Changing public video to private removes it from ES index.
	privVis := api.VisibilityPrivate
	if _, err := st.UpdateVideo(ctx, api.UpdateVideoInput{
		VideoUUID:      vPub.VideoUUID,
		ActorAccountID: "acct-a",
		Visibility:     &privVis,
		Now:            now + 400,
	}); err != nil {
		t.Fatalf("change to private: %v", err)
	}
	if !slices.Contains(search.deleted, vPub.VideoID) {
		t.Fatalf("expected ES delete on visibility->private, got %v", search.deleted)
	}

	// ResolveAccess exposes exact port metadata.
	accessInfo, found, err := st.ResolveAccess(ctx, vPw.ShortCode)
	if err != nil || !found || accessInfo.Visibility != api.VisibilityPassword || accessInfo.CommentMinDays != 7 || accessInfo.PartLinks["1"] != "link-1" {
		t.Fatalf("unexpected ResolveAccess: %+v found=%v err=%v", accessInfo, found, err)
	}
}

func TestVideosShortsTimedStoryCollaboratorsChaptersHeatmapAndLifecycle(t *testing.T) {
	ctx, st, search, clk, conn := newTestVideoStore(t)
	now := clk.now.UnixMilli()

	// 1. Vertical short video + timed story.
	shortV, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID: "acct-1",
		AuthorUID:       101,
		Format:          api.FormatShortVertical,
		AspectWidth:     9,
		AspectHeight:    16,
		Title:           "Vertical Short",
		Duration:        15,
		Parts:           []api.VideoPart{{PartID: 1, Title: "Clip", Link: "short-1", Duration: 15}},
		Now:             now,
	})
	if err != nil {
		t.Fatal(err)
	}
	shortV, err = st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: shortV.VideoUUID, Now: now + 10})
	if err != nil {
		t.Fatal(err)
	}
	shorts, hasMore, err := st.ListShortsCursor(ctx, api.ShortsCursorQuery{Limit: 10})
	if err != nil || hasMore || len(shorts) != 1 || shorts[0].VideoUUID != shortV.VideoUUID {
		t.Fatalf("ListShortsCursor unexpected: %+v hasMore=%v err=%v", shorts, hasMore, err)
	}

	storyExp := now + int64((2 * time.Hour).Milliseconds())
	storyV, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID: "acct-1",
		AuthorUID:       101,
		Format:          api.FormatStory,
		ExpiresAt:       storyExp,
		Title:           "24h Story",
		Duration:        10,
		Parts:           []api.VideoPart{{PartID: 1, Title: "S1", Link: "story-1", Duration: 10}},
		Now:             now,
	})
	if err != nil {
		t.Fatal(err)
	}
	storyV, err = st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: storyV.VideoUUID, Now: now + 20})
	if err != nil {
		t.Fatal(err)
	}
	if active, total, err := st.ListActiveStories(ctx, api.StoriesQuery{Now: now + 1000, Page: 1, PageSize: 10}); err != nil || total != 1 || len(active) != 1 {
		t.Fatalf("active story missing: total=%d err=%v", total, err)
	}

	// Expire story via background job -> becomes private, deleted from ES, listed in archive.
	expiredCount, err := st.ExpireDueStories(ctx, storyExp+1000)
	if err != nil || expiredCount != 1 {
		t.Fatalf("ExpireDueStories=%d want 1 err=%v", expiredCount, err)
	}
	if !slices.Contains(search.deleted, storyV.VideoID) {
		t.Fatalf("expired story not removed from ES: %v", search.deleted)
	}
	if archived, total, err := st.ListMyArchivedStories(ctx, "acct-1", storyExp+1000, 1, 10); err != nil || total != 1 || len(archived) != 1 || archived[0].Visibility != api.VisibilityPrivate {
		t.Fatalf("archived stories mismatch: total=%d rows=%+v err=%v", total, archived, err)
	}

	// 2. Multi-creator collaboration: invite -> accept -> visible in co-creator's listings, AuthorFeed, and Space!
	if _, err := st.InviteCollaborator(ctx, api.InviteCollaboratorInput{
		VideoUUID:       shortV.VideoUUID,
		OwnerAccountID:  "acct-1",
		TargetAccountID: "acct-2",
		TargetUID:       202,
		Role:            "Editor",
		Now:             now + 100,
	}); err != nil {
		t.Fatalf("InviteCollaborator: %v", err)
	}
	if entries, total, err := st.ListMyCollaborations(ctx, "acct-2", api.CollaboratorPending, 1, 10); err != nil || total != 1 || len(entries) != 1 {
		t.Fatalf("ListMyCollaborations pending: total=%d err=%v", total, err)
	}
	if _, err := st.RespondCollaboration(ctx, shortV.VideoUUID, "acct-2", 202, true, now+200); err != nil {
		t.Fatalf("RespondCollaboration accept: %v", err)
	}
	coUID := int64(202)
	if pub, total, err := st.ListPublished(ctx, api.ListQuery{AuthorUID: &coUID, Page: 1, PageSize: 10, Now: now + 300}); err != nil || total != 1 || len(pub) != 1 {
		t.Fatalf("co-creator ListPublished failed: total=%d err=%v", total, err)
	}
	feed := AuthorFeedReader{Store: conn}
	if items, total, err := feed.PageByAuthors(ctx, []string{"acct-2"}, 1, 10); err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("co-creator AuthorFeed failed: total=%d err=%v", total, err)
	}
	if works, _, err := st.ListWorksForSpace(ctx, content.SpaceQuery{AuthorAccountID: "acct-2", Limit: 10}, false, now+300); err != nil || len(works) != 1 {
		t.Fatalf("co-creator space.works failed: works=%+v err=%v", works, err)
	}

	// 3. Part chapters & OP/ED validation + persistence.
	introStart, introEnd := 0.0, 5.0
	outroStart, outroEnd := 12.0, 15.0
	// Overlapping chapters rejected:
	if _, err := st.UpdatePartChapters(ctx, api.UpdatePartChaptersInput{
		VideoRef:       shortV.VideoUUID,
		PartID:         1,
		ActorAccountID: "acct-2", // accepted co-creator can edit!
		Chapters: []api.Chapter{
			{Title: "A", StartSeconds: 0, EndSeconds: 8},
			{Title: "B", StartSeconds: 7, EndSeconds: 12},
		},
		Now: now + 400,
	}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("overlapping chapters must fail, got %v", err)
	}
	// Valid chapters + segments accepted by co-creator:
	part, err := st.UpdatePartChapters(ctx, api.UpdatePartChaptersInput{
		VideoRef:       shortV.VideoUUID,
		PartID:         1,
		ActorAccountID: "acct-2",
		Chapters: []api.Chapter{
			{Title: "Intro", StartSeconds: 0, EndSeconds: 5},
			{Title: "Main", StartSeconds: 5, EndSeconds: 12},
		},
		Segments: &api.PartSegments{
			IntroStartSeconds: &introStart,
			IntroEndSeconds:   &introEnd,
			OutroStartSeconds: &outroStart,
			OutroEndSeconds:   &outroEnd,
		},
		Now: now + 500,
	})
	if err != nil || len(part.Chapters) != 2 || part.Segments == nil || *part.Segments.OutroEndSeconds != 15.0 {
		t.Fatalf("UpdatePartChapters failed: %+v err=%v", part, err)
	}

	// 4. Heatmap persistence: two flushes preserve 100-element array and sum cleanly.
	hmStore := HeatmapStore{Store: conn}
	var d1, d2 [heatmap.BucketCount]int64
	d1[12] = 4
	d1[55] = 2
	d2[12] = 6
	d2[99] = 1
	if err := hmStore.FlushHeatmap(ctx, map[heatmap.Key][heatmap.BucketCount]int64{{VideoUUID: shortV.VideoUUID, PartID: 1}: d1}, now+600); err != nil {
		t.Fatalf("first heatmap flush: %v", err)
	}
	if err := hmStore.FlushHeatmap(ctx, map[heatmap.Key][heatmap.BucketCount]int64{{VideoUUID: shortV.VideoUUID, PartID: 1}: d2}, now+700); err != nil {
		t.Fatalf("second heatmap flush: %v", err)
	}
	rec, err := hmStore.GetHeatmap(ctx, shortV.VideoUUID, 1)
	if err != nil || rec.TotalSamples != 13 || rec.Buckets[12] != 10 || rec.Buckets[55] != 2 || rec.Buckets[99] != 1 {
		t.Fatalf("unexpected heatmap doc: %+v err=%v", rec, err)
	}

	// 5. Data export redacts password hash/secret; cleanup deletes draft+private while keeping published public.
	pwDraft, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID: "acct-1",
		AuthorUID:       101,
		SaveAsDraft:     true,
		Visibility:      api.VisibilityPassword,
		Password:        "topsecret99",
		Title:           "Secret Draft",
		Now:             now + 800,
	})
	if err != nil {
		t.Fatal(err)
	}
	exported, err := st.ExportAccountVideos(ctx, "acct-1")
	if err != nil {
		t.Fatalf("ExportAccountVideos: %v", err)
	}
	if strings.Contains(string(exported), "argon2id") || strings.Contains(string(exported), "topsecret99") {
		t.Fatalf("export leaked sensitive credential data: %s", string(exported))
	}
	if err := st.CleanupAccountVideos(ctx, "acct-1", now+900); err != nil {
		t.Fatalf("CleanupAccountVideos: %v", err)
	}
	// Draft and archived private story are deleted; published public shortV remains!
	if _, err := st.GetByRef(ctx, pwDraft.VideoUUID, true); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("cleanup should have deleted draft, got err=%v", err)
	}
	if _, err := st.GetByRef(ctx, storyV.VideoUUID, true); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("cleanup should have deleted private archived story, got err=%v", err)
	}
	if kept, err := st.GetByRef(ctx, shortV.VideoUUID, false); err != nil || kept.VideoUUID != shortV.VideoUUID {
		t.Fatalf("cleanup must keep published public video intact: %+v err=%v", kept, err)
	}
}

func TestVideosTagContentSourceAndPhase4PersistenceMongo(t *testing.T) {
	ctx, st, _, clk, _ := newTestVideoStore(t)
	now := clk.now.UnixMilli()

	// 1. Public youth-approved video tagged [10, 20].
	v1, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID:             "author-a",
		AuthorUID:                   100,
		Visibility:                  api.VisibilityPublic,
		YouthPoolApproved:           true,
		ContainsCommercialPromotion: true,
		DisclosureLabel:             "含合作推广",
		Title:                       "Public Youth Tagged Video",
		Duration:                    60,
		TagIDs:                      []int64{10, 20},
		Parts:                       []api.VideoPart{{PartID: 1, Title: "P1", Link: "s1", Duration: 60}},
		Now:                         now,
	})
	if err != nil {
		t.Fatal(err)
	}
	v1, err = st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: v1.VideoUUID, Now: now + 10})
	if err != nil {
		t.Fatal(err)
	}
	if !v1.ContainsCommercialPromotion || v1.DisclosureLabel != "含合作推广" {
		t.Fatalf("expected commercial disclosure persisted on v1, got %+v", v1)
	}

	// 2. Public non-youth video by author-b tagged [10, 30].
	v2, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID:   "author-b",
		AuthorUID:         200,
		Visibility:        api.VisibilityPublic,
		YouthPoolApproved: false,
		Title:             "Public Non-Youth Video",
		Duration:          90,
		TagIDs:            []int64{10, 30},
		Parts:             []api.VideoPart{{PartID: 1, Title: "P1", Link: "s2", Duration: 90}},
		Now:               now + 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	v2, err = st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: v2.VideoUUID, Now: now + 110})
	if err != nil {
		t.Fatal(err)
	}

	// 3. Sponsors-only video tagged [10] with RequiredTierID + IsTrialPreview: MUST NOT leak into public tag feed!
	v3, err := st.CreateDraft(ctx, api.CreateDraftInput{
		AuthorAccountID: "author-a",
		AuthorUID:       100,
		Visibility:      api.VisibilitySponsorsOnly,
		RequiredTierID:  "tier-vip-1",
		IsTrialPreview:  true,
		Title:           "Sponsor Only Video",
		Duration:        120,
		TagIDs:          []int64{10},
		Parts:           []api.VideoPart{{PartID: 1, Title: "P1", Link: "s3", Duration: 120}},
		Now:             now + 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	v3, err = st.ApproveDraft(ctx, api.ApproveInput{VideoUUID: v3.VideoUUID, Now: now + 210})
	if err != nil {
		t.Fatal(err)
	}
	if v3.Visibility != api.VisibilitySponsorsOnly || v3.RequiredTierID != "tier-vip-1" || !v3.IsTrialPreview {
		t.Fatalf("expected sponsor/trial fields persisted on v3, got %+v", v3)
	}
	// ResolveAccess exposes sponsors_only without changing VideoAccessInfo shape!
	acc, found, err := st.ResolveAccess(ctx, v3.VideoUUID)
	if err != nil || !found || acc.Visibility != api.VisibilitySponsorsOnly {
		t.Fatalf("expected ResolveAccess visibility=sponsors_only, got %+v found=%v err=%v", acc, found, err)
	}

	// 4. tags.content-sources@1 CountVideosByTagIDs & ListVideosByTagIDs exclude sponsors_only v3!
	cnt, err := st.CountVideosByTagIDs(ctx, []int64{10}, now+300)
	if err != nil || cnt != 2 {
		t.Fatalf("CountVideosByTagIDs = %d want 2 err=%v", cnt, err)
	}
	items, hasMore, err := st.ListVideosByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{10}, Sort: "latest", Limit: 10}, now+300)
	if err != nil || hasMore || len(items) != 2 || items[0].ID != v2.VideoUUID || items[1].ID != v1.VideoUUID {
		t.Fatalf("ListVideosByTagIDs latest unexpected: %+v hasMore=%v err=%v", items, hasMore, err)
	}

	// 5. YouthOnly filters out v2.
	youthItems, _, err := st.ListVideosByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{10}, YouthOnly: true, Limit: 10}, now+300)
	if err != nil || len(youthItems) != 1 || youthItems[0].ID != v1.VideoUUID {
		t.Fatalf("YouthOnly filter mismatch: %+v err=%v", youthItems, err)
	}

	// 6. BlockedAuthors filters out author-b (v2).
	noAuthorB, _, err := st.ListVideosByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{10}, BlockedAuthors: []string{"author-b"}, Limit: 10}, now+300)
	if err != nil || len(noAuthorB) != 1 || noAuthorB[0].ID != v1.VideoUUID {
		t.Fatalf("BlockedAuthors filter mismatch: %+v err=%v", noAuthorB, err)
	}

	// 7. BlockedTagIDs filters out tag 30 (v2).
	noTag30, _, err := st.ListVideosByTagIDs(ctx, content.TagContentQuery{TagIDs: []int64{10}, BlockedTagIDs: []int64{30}, Limit: 10}, now+300)
	if err != nil || len(noTag30) != 1 || noTag30[0].ID != v1.VideoUUID {
		t.Fatalf("BlockedTagIDs filter mismatch: %+v err=%v", noTag30, err)
	}

	// 8. ListPublished with expanded $in tagIds [20, 30] matches both v1 and v2!
	pubRows, pubTotal, err := st.ListPublished(ctx, api.ListQuery{TagIDs: []int64{20, 30}, Page: 1, PageSize: 10, Now: now + 300})
	if err != nil || pubTotal != 2 || len(pubRows) != 2 {
		t.Fatalf("ListPublished expanded TagIDs mismatch: total=%d rows=%+v err=%v", pubTotal, pubRows, err)
	}
}
