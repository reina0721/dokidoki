package videos

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

type FollowingReader interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type BlockRelationsReader interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type SpaceInputs struct {
	Store      api.Store
	Following  FollowingReader
	Clock      clock.Source
	Space      content.SpaceSink
	Embeds     content.EmbedSink
	TagSources content.TagContentSink
}

func RegisterSpace(in SpaceInputs) error {
	if in.Store == nil {
		return errors.New("videos space registration requires store")
	}
	checkFollow := func(ctx context.Context, viewerID, authorID string) (bool, error) {
		if viewerID == "" || authorID == "" || in.Following == nil {
			return false, nil
		}
		return in.Following.IsFollowing(ctx, viewerID, authorID)
	}
	if in.Space != nil {
		if err := in.Space.AddSpaceProvider(content.SpaceProvider{
			Kind: "video",
			ListWorks: func(ctx context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error) {
				isFollower, _ := checkFollow(ctx, q.ViewerAccountID, q.AuthorAccountID)
				return in.Store.ListWorksForSpace(ctx, q, isFollower, clock.Now(in.Clock).UnixMilli())
			},
			CountWorks: func(ctx context.Context, q content.SpaceQuery) (int64, error) {
				isFollower, _ := checkFollow(ctx, q.ViewerAccountID, q.AuthorAccountID)
				return in.Store.CountWorksForSpace(ctx, q, isFollower, clock.Now(in.Clock).UnixMilli())
			},
			ResolveWorks: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.WorkSummary, error) {
				return in.Store.ResolveWorksForSpace(ctx, viewerAccountID, ids, func(c context.Context, authorID string) (bool, error) {
					return checkFollow(c, viewerAccountID, authorID)
				}, clock.Now(in.Clock).UnixMilli())
			},
		}); err != nil {
			return err
		}
	}
	if in.Embeds != nil {
		if err := in.Embeds.AddEmbedResolver(content.EmbedResolver{
			Kind: "video",
			BatchResolve: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.EmbedCard, error) {
				return in.Store.BatchResolveEmbeds(ctx, viewerAccountID, ids, func(c context.Context, authorID string) (bool, error) {
					return checkFollow(c, viewerAccountID, authorID)
				}, clock.Now(in.Clock).UnixMilli())
			},
		}); err != nil {
			return err
		}
	}
	if in.TagSources != nil {
		if err := in.TagSources.AddTagContentSource(content.TagContentSource{
			Kind: "video",
			ListByTagIDs: func(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
				return in.Store.ListVideosByTagIDs(ctx, q, clock.Now(in.Clock).UnixMilli())
			},
			CountByTags: func(ctx context.Context, tagIDs []int64) (int64, error) {
				return in.Store.CountVideosByTagIDs(ctx, tagIDs, clock.Now(in.Clock).UnixMilli())
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

type CommentTargetInputs struct {
	Store        api.Store
	Following    FollowingReader
	Blocking     BlockRelationsReader
	Entitlements entitlement.Evaluator
	Clock        clock.Source
	Targets      content.TargetSink
}

func RegisterCommentTarget(in CommentTargetInputs) error {
	if in.Store == nil || in.Targets == nil {
		return errors.New("videos comment target registration requires store and sink")
	}
	return in.Targets.AddTargetResolver(content.TargetResolver{
		TargetType: "video",
		Resolve: func(ctx context.Context, ref, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error) {
			v, err := in.Store.GetByRef(ctx, ref, false)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			now := clock.Now(in.Clock).UnixMilli()
			accessible := true
			denyingReason := ""
			isParticipant := viewerAccountID != "" && (viewerAccountID == v.AuthorAccountID || slices.Contains(v.AcceptedParticipantAccountIDs, viewerAccountID))
			if !isParticipant {
				if v.Format == api.FormatStory && v.ExpiresAt > 0 && v.ExpiresAt <= now {
					accessible = false
					denyingReason = "expired"
				} else {
					switch v.Visibility {
					case api.VisibilityPrivate:
						accessible = false
						denyingReason = "private"
					case api.VisibilityFollowersOnly:
						if viewerAccountID == "" || in.Following == nil {
							accessible = false
							denyingReason = "followers_only"
						} else if ok, fErr := in.Following.IsFollowing(ctx, viewerAccountID, v.AuthorAccountID); fErr != nil || !ok {
							accessible = false
							denyingReason = "followers_only"
						}
					case api.VisibilityPassword:
						if unlockToken == "" {
							accessible = false
							denyingReason = "password_required"
						} else if ok, uErr := in.Store.VerifyUnlockToken(ctx, v.VideoUUID, unlockToken); uErr != nil || !ok {
							accessible = false
							denyingReason = "password_required"
						}
					case api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
						if !v.IsTrialPreview {
							if in.Entitlements == nil {
								accessible = false
								denyingReason = "entitlement_required"
							} else if dec, eErr := in.Entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
								ViewerAccountID:  viewerAccountID,
								CreatorAccountID: v.AuthorAccountID,
								WorkKind:         "video",
								WorkID:           v.VideoUUID,
								RequiredGate:     v.Visibility,
								RequiredTierID:   v.RequiredTierID,
								IsTrialPreview:   v.IsTrialPreview,
							}); eErr != nil || !dec.Allowed {
								accessible = false
								denyingReason = "entitlement_required"
							}
						}
					}
				}
				if accessible && viewerAccountID != "" && in.Blocking != nil {
					if _, byOther, _, bErr := in.Blocking.BlockRelations(ctx, viewerAccountID, v.AuthorAccountID, v.AuthorUID); bErr == nil && byOther {
						accessible = false
						denyingReason = "blocked"
					}
				}
			}
			return content.ResolvedTarget{
				TargetType:      "video",
				TargetID:        v.VideoUUID,
				LegacyVideoID:   v.VideoID,
				OwnerAccountID:  v.AuthorAccountID,
				OwnerUID:        v.AuthorUID,
				Accessible:      accessible,
				DenyingReason:   denyingReason,
				Policy:          content.CommentPolicy{Mode: v.CommentPolicy.Mode, MinFollowDays: v.CommentPolicy.MinFollowDays},
				DurationSeconds: v.Duration,
			}, true, nil
		},
	})
}

type SchedulerInputs struct {
	Store     api.Store
	Clock     clock.Source
	Handlers  jobs.HandlerSink
	Schedules jobs.ScheduleSink
}

func RegisterScheduler(in SchedulerInputs) error {
	if in.Store == nil || in.Handlers == nil || in.Schedules == nil {
		return errors.New("videos scheduler registration requires store, handlers, and schedules")
	}
	if err := in.Handlers.AddHandler(jobs.HandlerSpec{
		ID:    "videos.publish-scheduled",
		Queue: jobs.QueueGeneral,
		Kind:  "videos.publish-scheduled",
		Lease: 2 * time.Minute,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			_, err := in.Store.PublishDueScheduled(ctx, clock.Now(in.Clock).UnixMilli())
			return err
		},
	}); err != nil {
		return err
	}
	if err := in.Handlers.AddHandler(jobs.HandlerSpec{
		ID:    "videos.expire-stories",
		Queue: jobs.QueueGeneral,
		Kind:  "videos.expire-stories",
		Lease: 2 * time.Minute,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			_, err := in.Store.ExpireDueStories(ctx, clock.Now(in.Clock).UnixMilli())
			return err
		},
	}); err != nil {
		return err
	}
	if err := in.Schedules.AddSchedule(jobs.ScheduleSpec{
		ID:       "videos.schedule-sweep",
		Queue:    jobs.QueueGeneral,
		Kind:     "videos.publish-scheduled",
		Interval: time.Minute,
	}); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(jobs.ScheduleSpec{
		ID:       "videos.story-sweep",
		Queue:    jobs.QueueGeneral,
		Kind:     "videos.expire-stories",
		Interval: 5 * time.Minute,
	})
}

type ExportInputs struct {
	Store api.Store
	Out   content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Store == nil || in.Out == nil {
		return errors.New("videos export registration requires store and sink")
	}
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "videos",
		Filename: "videos-export.json",
		Export:   in.Store.ExportAccountVideos,
	})
}

type CleanupInputs struct {
	Store api.Store
	Clock clock.Source
	Out   content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Store == nil || in.Out == nil {
		return errors.New("videos cleanup registration requires store and sink")
	}
	return in.Out.AddCleanupHook(content.CleanupHook{
		ID: "videos",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return in.Store.CleanupAccountVideos(ctx, accountID, clock.Now(in.Clock).UnixMilli())
		},
	})
}

type FeedSourceInputs struct {
	Store   api.Store
	Clock   clock.Source
	Sources content.FeedSink
}

// RegisterFeedSource contributes feed.sources@1 (Kind: "video") backed by videos.store@1.
func RegisterFeedSource(in FeedSourceInputs) error {
	if in.Store == nil || in.Sources == nil {
		return errors.New("videos feed source registration requires store and sink")
	}
	return in.Sources.AddFeedSource(content.FeedSource{
		Kind: "video",
		ListFeed: func(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			return in.Store.ListFeedVideos(ctx, q, clock.Now(in.Clock).UnixMilli())
		},
	})
}

type SearchSourceInputs struct {
	Store   api.Store
	Clock   clock.Source
	Sources content.SearchSink
}

// RegisterSearchSource contributes search.sources@1 (Kind: "video") for federated fallback search.
func RegisterSearchSource(in SearchSourceInputs) error {
	if in.Store == nil || in.Sources == nil {
		return errors.New("videos search source registration requires store and sink")
	}
	return in.Sources.AddSearchSource(content.SearchSource{
		Kind: "video",
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			return in.Store.SearchLocalVideos(ctx, q, clock.Now(in.Clock).UnixMilli())
		},
	})
}

type PublishHookInputs struct {
	Store api.Store
	Clock clock.Source
	Hooks content.PublishHookSink
}

// RegisterPublishHook contributes studio.publish-hooks@1 (Kind: "video") for scheduled studio publishing.
func RegisterPublishHook(in PublishHookInputs) error {
	if in.Store == nil || in.Hooks == nil {
		return errors.New("videos publish hook registration requires store and sink")
	}
	return in.Hooks.AddPublishHook(content.PublishHook{
		Kind: "video",
		Publish: func(ctx context.Context, authorAccountID, targetID string, payload []byte, now int64) (string, error) {
			if now <= 0 {
				now = clock.Now(in.Clock).UnixMilli()
			}
			return in.Store.PublishFromStudio(ctx, authorAccountID, targetID, payload, now)
		},
	})
}
