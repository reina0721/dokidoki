package videos

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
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

	sp, em := &captureSpace{}, &captureEmbed{}
	if err := RegisterSpace(SpaceInputs{Store: st, Space: sp, Embeds: em}); err != nil {
		t.Fatalf("RegisterSpace: %v", err)
	}
	if len(sp.providers) != 1 || sp.providers[0].Kind != "video" || len(em.resolvers) != 1 || em.resolvers[0].Kind != "video" {
		t.Fatalf("unexpected space/embed contributions: %+v %+v", sp.providers, em.resolvers)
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
}
