package videos

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

type stubStore struct{ api.Store }

func (stubStore) GetByRef(_ context.Context, ref string, _ bool) (api.Video, error) {
	if ref == "v-pw" {
		return api.Video{
			VideoUUID:       "v-pw",
			VideoID:         10,
			Status:          api.StatusPublished,
			Visibility:      api.VisibilityPassword,
			AuthorAccountID: "author-1",
			AuthorUID:       1,
			Duration:        120,
			CommentPolicy:   api.CommentPolicy{Mode: api.CommentPolicyFollowersOnly},
		}, nil
	}
	if ref == "v-vip" {
		return api.Video{
			VideoUUID:       "v-vip",
			VideoID:         11,
			Status:          api.StatusPublished,
			Visibility:      api.VisibilityVIPOnly,
			AuthorAccountID: "author-1",
			AuthorUID:       1,
			Duration:        60,
			CommentPolicy:   api.CommentPolicy{Mode: api.CommentPolicyOpen},
		}, nil
	}
	return api.Video{}, api.ErrNotFound
}
func (stubStore) VerifyUnlockToken(_ context.Context, _, tok string) (bool, error) {
	return tok == "good-token", nil
}
func (stubStore) PublishDueScheduled(context.Context, int64) (int, error) { return 2, nil }
func (stubStore) ExpireDueStories(context.Context, int64) (int, error)    { return 1, nil }
func (stubStore) ExportAccountVideos(context.Context, string) ([]byte, error) {
	return []byte(`{"videos":[]}`), nil
}
func (stubStore) CleanupAccountVideos(context.Context, string, int64) error { return nil }
func (stubStore) ListFeedVideos(_ context.Context, q content.FeedQuery, _ int64) ([]content.FeedItem, bool, error) {
	return []content.FeedItem{{Kind: "video", ID: "v-1", Title: "Demo", AuthorAccountID: "author-1"}}, false, nil
}
func (stubStore) SearchLocalVideos(_ context.Context, q content.SearchFallbackQuery, _ int64) ([]content.SearchItem, error) {
	return []content.SearchItem{{Kind: "video", ID: "v-1", Title: "Matched " + q.Keyword, AuthorAccountID: "author-1"}}, nil
}
func (stubStore) ListVideosByTagIDs(_ context.Context, q content.TagContentQuery, _ int64) ([]content.TagWorkItem, bool, error) {
	return []content.TagWorkItem{{Kind: "video", ID: "v-1", Title: "Tagged Video", AuthorAccountID: "author-1", TagIDs: q.TagIDs}}, false, nil
}
func (stubStore) CountVideosByTagIDs(_ context.Context, _ []int64, _ int64) (int64, error) {
	return 3, nil
}
func (stubStore) PublishFromStudio(_ context.Context, _, targetID string, _ []byte, _ int64) (string, error) {
	if targetID != "" {
		return targetID, nil
	}
	return "v-published-new", nil
}

type captureSearchSources struct{ sources []content.SearchSource }

func (c *captureSearchSources) AddSearchSource(s content.SearchSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type capturePublishHooks struct{ hooks []content.PublishHook }

func (c *capturePublishHooks) AddPublishHook(h content.PublishHook) error {
	c.hooks = append(c.hooks, h)
	return nil
}

type captureFeedSources struct{ sources []content.FeedSource }

func (c *captureFeedSources) AddFeedSource(s content.FeedSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type captureSpace struct{ providers []content.SpaceProvider }

func (c *captureSpace) AddSpaceProvider(p content.SpaceProvider) error {
	c.providers = append(c.providers, p)
	return nil
}

type captureEmbed struct{ resolvers []content.EmbedResolver }

func (c *captureEmbed) AddEmbedResolver(r content.EmbedResolver) error {
	c.resolvers = append(c.resolvers, r)
	return nil
}

type captureTagSources struct{ sources []content.TagContentSource }

func (c *captureTagSources) AddTagContentSource(s content.TagContentSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type passiveEntitlementStub struct{ allow bool }

func (s passiveEntitlementStub) CheckWorkAccess(_ context.Context, _ entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	return entitlement.WorkAccessDecision{Allowed: s.allow}, nil
}
func (s passiveEntitlementStub) GetPlaybackPolicy(context.Context, string, string, string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{}, nil
}

type captureTargets struct{ resolvers []content.TargetResolver }

func (c *captureTargets) AddTargetResolver(r content.TargetResolver) error {
	c.resolvers = append(c.resolvers, r)
	return nil
}

type captureJobs struct {
	handlers  []jobs.HandlerSpec
	schedules []jobs.ScheduleSpec
}

func (c *captureJobs) AddHandler(h jobs.HandlerSpec) error   { c.handlers = append(c.handlers, h); return nil }
func (c *captureJobs) AddSchedule(s jobs.ScheduleSpec) error { c.schedules = append(c.schedules, s); return nil }

type captureExport struct{ sources []content.ExportSource }

func (c *captureExport) AddExportSource(s content.ExportSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type captureCleanup struct{ hooks []content.CleanupHook }

func (c *captureCleanup) AddCleanupHook(h content.CleanupHook) error {
	c.hooks = append(c.hooks, h)
	return nil
}

func TestPassiveRegistrations(t *testing.T) {
	st := stubStore{}

	sp, em, ts := &captureSpace{}, &captureEmbed{}, &captureTagSources{}
	if err := RegisterSpace(SpaceInputs{Store: st, Space: sp, Embeds: em, TagSources: ts}); err != nil {
		t.Fatalf("RegisterSpace: %v", err)
	}
	if len(sp.providers) != 1 || sp.providers[0].Kind != "video" || len(em.resolvers) != 1 || em.resolvers[0].Kind != "video" || len(ts.sources) != 1 || ts.sources[0].Kind != "video" {
		t.Fatalf("unexpected space/embed/tag-source contributions: %+v %+v %+v", sp.providers, em.resolvers, ts.sources)
	}
	tItems, tMore, tErr := ts.sources[0].ListByTagIDs(context.Background(), content.TagContentQuery{TagIDs: []int64{42}, Limit: 10})
	if tErr != nil || tMore || len(tItems) != 1 || tItems[0].Kind != "video" || tItems[0].ID != "v-1" {
		t.Fatalf("tags.content-sources ListByTagIDs failed: %+v more=%v err=%v", tItems, tMore, tErr)
	}
	tCount, cErr := ts.sources[0].CountByTags(context.Background(), []int64{42})
	if cErr != nil || tCount != 3 {
		t.Fatalf("tags.content-sources CountByTags=%d err=%v", tCount, cErr)
	}

	tg := &captureTargets{}
	if err := RegisterCommentTarget(CommentTargetInputs{Store: st, Targets: tg}); err != nil {
		t.Fatalf("RegisterCommentTarget: %v", err)
	}
	if len(tg.resolvers) != 1 || tg.resolvers[0].TargetType != "video" {
		t.Fatalf("unexpected comment targets: %+v", tg.resolvers)
	}
	denied, found, err := tg.resolvers[0].Resolve(context.Background(), "v-pw", "viewer-2", "")
	if err != nil || !found || denied.Accessible || denied.DenyingReason != "password_required" {
		t.Fatalf("expected password_required denial, got %+v found=%v err=%v", denied, found, err)
	}
	allowed, found, err := tg.resolvers[0].Resolve(context.Background(), "v-pw", "viewer-2", "good-token")
	if err != nil || !found || !allowed.Accessible || allowed.Policy.Mode != api.CommentPolicyFollowersOnly {
		t.Fatalf("expected allowed with valid unlock token, got %+v found=%v err=%v", allowed, found, err)
	}
	vipDenied, found, err := tg.resolvers[0].Resolve(context.Background(), "v-vip", "viewer-2", "")
	if err != nil || !found || vipDenied.Accessible || vipDenied.DenyingReason != "entitlement_required" {
		t.Fatalf("expected entitlement_required fail-closed denial, got %+v found=%v err=%v", vipDenied, found, err)
	}
	tgEnt := &captureTargets{}
	if err := RegisterCommentTarget(CommentTargetInputs{Store: st, Entitlements: passiveEntitlementStub{allow: true}, Targets: tgEnt}); err != nil {
		t.Fatalf("RegisterCommentTarget with entitlements: %v", err)
	}
	vipAllowed, found, err := tgEnt.resolvers[0].Resolve(context.Background(), "v-vip", "viewer-2", "")
	if err != nil || !found || !vipAllowed.Accessible {
		t.Fatalf("expected allowed VIP comment target, got %+v found=%v err=%v", vipAllowed, found, err)
	}

	cj := &captureJobs{}
	if err := RegisterScheduler(SchedulerInputs{Store: st, Handlers: cj, Schedules: cj}); err != nil {
		t.Fatalf("RegisterScheduler: %v", err)
	}
	if len(cj.handlers) != 2 || len(cj.schedules) != 2 {
		t.Fatalf("expected 2 handlers and 2 schedules, got %d/%d", len(cj.handlers), len(cj.schedules))
	}

	ex := &captureExport{}
	if err := RegisterExport(ExportInputs{Store: st, Out: ex}); err != nil {
		t.Fatalf("RegisterExport: %v", err)
	}
	if len(ex.sources) != 1 || ex.sources[0].ID != "videos" || ex.sources[0].Filename != "videos-export.json" {
		t.Fatalf("unexpected export source: %+v", ex.sources)
	}

	cl := &captureCleanup{}
	if err := RegisterCleanup(CleanupInputs{Store: st, Out: cl}); err != nil {
		t.Fatalf("RegisterCleanup: %v", err)
	}
	if len(cl.hooks) != 1 || cl.hooks[0].ID != "videos" {
		t.Fatalf("unexpected cleanup hook: %+v", cl.hooks)
	}

	fs := &captureFeedSources{}
	if err := RegisterFeedSource(FeedSourceInputs{Store: st, Sources: fs}); err != nil {
		t.Fatalf("RegisterFeedSource: %v", err)
	}
	if len(fs.sources) != 1 || fs.sources[0].Kind != "video" {
		t.Fatalf("unexpected feed source: %+v", fs.sources)
	}
	items, hasMore, err := fs.sources[0].ListFeed(context.Background(), content.FeedQuery{AuthorAccountIDs: []string{"author-1"}, Limit: 10})
	if err != nil || hasMore || len(items) != 1 || items[0].Kind != "video" {
		t.Fatalf("ListFeed: items=%+v hasMore=%v err=%v", items, hasMore, err)
	}

	ss := &captureSearchSources{}
	if err := RegisterSearchSource(SearchSourceInputs{Store: st, Sources: ss}); err != nil {
		t.Fatalf("RegisterSearchSource: %v", err)
	}
	if len(ss.sources) != 1 || ss.sources[0].Kind != "video" {
		t.Fatalf("unexpected search source: %+v", ss.sources)
	}
	sItems, err := ss.sources[0].SearchLocal(context.Background(), content.SearchFallbackQuery{Keyword: "go", Limit: 5})
	if err != nil || len(sItems) != 1 || sItems[0].Kind != "video" {
		t.Fatalf("SearchLocal: items=%+v err=%v", sItems, err)
	}

	ph := &capturePublishHooks{}
	if err := RegisterPublishHook(PublishHookInputs{Store: st, Hooks: ph}); err != nil {
		t.Fatalf("RegisterPublishHook: %v", err)
	}
	if len(ph.hooks) != 1 || ph.hooks[0].Kind != "video" {
		t.Fatalf("unexpected publish hook: %+v", ph.hooks)
	}
	pubID, err := ph.hooks[0].Publish(context.Background(), "author-1", "v-draft-1", nil, 1700000000000)
	if err != nil || pubID != "v-draft-1" {
		t.Fatalf("PublishHook: pubID=%q err=%v", pubID, err)
	}
}
