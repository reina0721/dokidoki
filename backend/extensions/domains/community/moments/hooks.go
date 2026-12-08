package moments

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/visibility"
)

type SpaceInputs struct {
	Store        api.Store
	Following    Following
	Mutual       Mutual
	FeedGroups   FeedGroups
	Blocking     BlockRelations
	Entitlements entitlement.Evaluator
	Works        content.SpaceSink
	Embeds       content.EmbedSink
	TagSources   content.TagContentSink
}

func firstCoverURL(media []api.MediaItem) string {
	for _, m := range media {
		if m.ImageKey != "" {
			return m.ImageKey
		}
	}
	return ""
}

func summarySnippet(body string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(body) <= maxRunes {
		return body
	}
	var b strings.Builder
	n := 0
	for _, r := range body {
		if n >= maxRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// RegisterSpace contributes space.works@1 (Kind: "moment"), content.embed-resolvers@1 (Kind: "moment"),
// and tags.content-sources@1 (Kind: "moment") from a thin unit depending solely on moments.store@1
// and optional relationship/blocking/entitlement ports.
func RegisterSpace(in SpaceInputs) error {
	chk := visibility.Checker{
		Following:    in.Following,
		Mutual:       in.Mutual,
		FeedGroups:   in.FeedGroups,
		Blocking:     in.Blocking,
		Entitlements: in.Entitlements,
	}
	if in.Works != nil {
		if err := in.Works.AddSpaceProvider(content.SpaceProvider{
			Kind:       "moment",
			ListWorks:  in.Store.ListSpaceWorks,
			CountWorks: in.Store.CountSpaceWorks,
			ResolveWorks: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.WorkSummary, error) {
				byID, err := in.Store.BatchGetByIDs(ctx, ids)
				if err != nil {
					return nil, err
				}
				out := make(map[string]content.WorkSummary, len(byID))
				for _, id := range ids {
					m, ok := byID[id]
					if !ok || m.Status != api.StatusPublished {
						continue
					}
					allowed, _, visErr := chk.CanView(ctx, viewerAccountID, m, false)
					if visErr != nil {
						return nil, visErr
					}
					if !allowed {
						continue
					}
					out[id] = content.WorkSummary{
						Kind:            "moment",
						ID:              m.MomentID,
						Title:           m.Title,
						Summary:         summarySnippet(m.Body, 200),
						CoverURL:        firstCoverURL(m.Media),
						AuthorAccountID: m.AuthorAccountID,
						AuthorUID:       m.AuthorUID,
						Visibility:      m.Visibility,
						AgeRating:       m.AgeRating,
						YouthApproved:   m.YouthPoolApproved,
						Popularity:      m.LikeCount + m.RepostCount + m.CommentCount,
						CreatedAt:       m.CreatedAt,
						UpdatedAt:       m.UpdatedAt,
					}
				}
				return out, nil
			},
		}); err != nil {
			return err
		}
	}
	if in.Embeds != nil {
		if err := in.Embeds.AddEmbedResolver(content.EmbedResolver{
			Kind: "moment",
			BatchResolve: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.EmbedCard, error) {
				byID, err := in.Store.BatchGetByIDs(ctx, ids)
				if err != nil {
					return nil, err
				}
				out := make(map[string]content.EmbedCard, len(ids))
				for _, id := range ids {
					m, ok := byID[id]
					if !ok || m.Status != api.StatusPublished {
						out[id] = content.EmbedCard{
							Kind:      "moment",
							ID:        id,
							Available: false,
							Reason:    "unavailable",
						}
						continue
					}
					allowed, _, visErr := chk.CanView(ctx, viewerAccountID, m, false)
					if visErr != nil {
						return nil, visErr
					}
					if !allowed {
						out[id] = content.EmbedCard{
							Kind:      "moment",
							ID:        id,
							Available: false,
							Reason:    "unavailable",
						}
						continue
					}
					out[id] = content.EmbedCard{
						Kind:      "moment",
						ID:        m.MomentID,
						Title:     m.Title,
						Summary:   summarySnippet(m.Body, 200),
						CoverURL:  firstCoverURL(m.Media),
						AuthorUID: m.AuthorUID,
						Available: true,
					}
				}
				return out, nil
			},
		}); err != nil {
			return err
		}
	}
	if in.TagSources != nil {
		if err := in.TagSources.AddTagContentSource(content.TagContentSource{
			Kind: "moment",
			ListByTagIDs: func(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
				if in.Store == nil || len(q.TagIDs) == 0 {
					return []content.TagWorkItem{}, false, nil
				}
				rows, hasMore, err := in.Store.ListMomentsByTagIDs(ctx, q)
				if err != nil {
					return nil, false, err
				}
				out := make([]content.TagWorkItem, 0, len(rows))
				for _, m := range rows {
					out = append(out, content.TagWorkItem{
						Kind:            "moment",
						ID:              m.MomentID,
						Title:           m.Title,
						Summary:         summarySnippet(m.Body, 200),
						CoverURL:        firstCoverURL(m.Media),
						AuthorAccountID: m.AuthorAccountID,
						AuthorUID:       m.AuthorUID,
						TagIDs:          slices.Clone(m.TagIDs),
						Popularity:      m.LikeCount + m.RepostCount + m.CommentCount,
						PublishedAt:     m.CreatedAt,
					})
				}
				return out, hasMore, nil
			},
			CountByTags: func(ctx context.Context, tagIDs []int64) (int64, error) {
				if in.Store == nil || len(tagIDs) == 0 {
					return 0, nil
				}
				return in.Store.CountMomentsByTagIDs(ctx, tagIDs)
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

type CommentTargetInputs struct {
	Store        api.Store
	Following    Following
	Mutual       Mutual
	FeedGroups   FeedGroups
	Blocking     BlockRelations
	Entitlements entitlement.Evaluator
	Targets      content.TargetSink
}

// RegisterCommentTarget contributes comments.targets@1 (TargetType: "moment").
func RegisterCommentTarget(in CommentTargetInputs) error {
	chk := visibility.Checker{
		Following:    in.Following,
		Mutual:       in.Mutual,
		FeedGroups:   in.FeedGroups,
		Blocking:     in.Blocking,
		Entitlements: in.Entitlements,
	}
	return in.Targets.AddTargetResolver(content.TargetResolver{
		TargetType: "moment",
		Resolve: func(ctx context.Context, ref, viewerAccountID, _ string) (content.ResolvedTarget, bool, error) {
			m, found, err := in.Store.GetByID(ctx, strings.TrimSpace(ref))
			if err != nil || !found {
				return content.ResolvedTarget{}, false, err
			}
			allowed, reason, err := chk.CanView(ctx, viewerAccountID, m, false)
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			mode := m.CommentPolicy.Mode
			if mode == "" {
				mode = api.CommentPolicyOpen
			}
			return content.ResolvedTarget{
				TargetType:     "moment",
				TargetID:       m.MomentID,
				OwnerAccountID: m.AuthorAccountID,
				OwnerUID:       m.AuthorUID,
				Accessible:     allowed,
				DenyingReason:  reason,
				Policy: content.CommentPolicy{
					Mode:          mode,
					MinFollowDays: m.CommentPolicy.MinFollowDays,
				},
			}, true, nil
		},
	})
}

type AssetUseInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

// RegisterAssetUses contributes assets.uses@1 ("moments") scanning all image & motion-video slots.
func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "moments",
		Reader: persistence.AssetReader{Store: in.Store},
	})
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

// RegisterExport contributes dataexport.sources@1 ("moments", "moments-export.json").
func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(content.ExportSource{
		ID:       "moments",
		Filename: "moments-export.json",
		Export:   in.Store.ExportAccountData,
	})
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

// RegisterCleanup contributes accounts.cleanup@1 ("moments") deleting private/pending/draft moments on anonymization.
func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(content.CleanupHook{
		ID:               "moments",
		AnonymizeAccount: in.Store.AnonymizeAccount,
	})
}

type FeedSourceInputs struct {
	AuthorFeed api.MomentAuthorFeed
	Sources    content.FeedSink
}

// RegisterFeedSource contributes feed.sources@1 (Kind: "moment") reusing moments.author-feed@1.
func RegisterFeedSource(in FeedSourceInputs) error {
	return in.Sources.AddFeedSource(content.FeedSource{
		Kind: "moment",
		ListFeed: func(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			if in.AuthorFeed == nil || len(q.AuthorAccountIDs) == 0 {
				return []content.FeedItem{}, false, nil
			}
			var beforeTime int64
			var beforeID string
			if q.HasCursor {
				beforeTime = q.BeforeCreatedAt
				beforeID = q.BeforeID
			}
			limit := q.Limit
			if limit <= 0 {
				limit = 20
			}
			rows, hasMore, err := in.AuthorFeed.CursorByAuthors(ctx, q.ViewerAccountID, q.AuthorAccountIDs, beforeTime, beforeID, limit)
			if err != nil {
				return nil, false, err
			}
			out := make([]content.FeedItem, 0, len(rows))
			for _, m := range rows {
				out = append(out, content.FeedItem{
					Kind:            "moment",
					ID:              m.MomentID,
					Title:           m.Title,
					Summary:         summarySnippet(m.Body, 200),
					CoverURL:        m.CoverURL,
					AuthorAccountID: m.AuthorAccountID,
					AuthorUID:       m.AuthorUID,
					CreatedAt:       m.CreatedAt,
					Extra: map[string]any{
						"momentId":     m.MomentID,
						"momentKind":   m.Kind,
						"body":         m.Body,
						"mediaCount":   m.MediaCount,
						"visibility":   m.Visibility,
						"repostCount":  m.RepostCount,
						"commentCount": m.CommentCount,
					},
				})
			}
			return out, hasMore, nil
		},
	})
}
