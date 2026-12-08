// Package contributions implements cross-leaf passive contribution adapters for domains.articles
// (space.works@1, content.embed-resolvers@1, tags.content-sources@1, comments.targets@1,
// dataexport.sources@1, accounts.cleanup@1, feed.sources@1).
package contributions

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

// Following structurally matches relationships.following@1.
type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

func toWorkSummary(a api.Article) content.WorkSummary {
	return content.WorkSummary{
		Kind:            "article",
		ID:              a.ArticleID,
		Title:           a.Title,
		Summary:         a.Summary,
		CoverURL:        a.Cover,
		AuthorAccountID: a.AuthorAccountID,
		AuthorUID:       a.AuthorUID,
		Visibility:      a.Visibility,
		AgeRating:       a.AgeRating,
		YouthApproved:   a.YouthPoolApproved,
		Popularity:      a.ViewCount,
		CreatedAt:       a.CreatedAt,
		UpdatedAt:       a.UpdatedAt,
	}
}

func canViewArticle(ctx context.Context, a api.Article, viewerAccountID string, following Following, entitlements entitlement.Evaluator) (bool, string, error) {
	isAuthor := viewerAccountID != "" && viewerAccountID == a.AuthorAccountID
	if a.Status != api.StatusPublished {
		return false, "not_published", nil
	}
	if isAuthor {
		return true, "", nil
	}
	switch a.Visibility {
	case api.VisibilityPublic, api.VisibilityUnlisted:
		return true, "", nil
	case api.VisibilityFollowersOnly:
		if viewerAccountID == "" || following == nil {
			return false, "followers_only", nil
		}
		ok, err := following.IsFollowing(ctx, viewerAccountID, a.AuthorAccountID)
		if err != nil {
			return false, "", err
		}
		if !ok {
			return false, "followers_only", nil
		}
		return true, "", nil
	case api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
		if a.IsTrialPreview {
			return true, "", nil
		}
		if viewerAccountID == "" || entitlements == nil {
			return false, a.Visibility, nil
		}
		dec, err := entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
			ViewerAccountID:  viewerAccountID,
			CreatorAccountID: a.AuthorAccountID,
			WorkKind:         "article",
			WorkID:           a.ArticleID,
			RequiredGate:     a.Visibility,
			RequiredTierID:   a.RequiredTierID,
			IsTrialPreview:   a.IsTrialPreview,
		})
		if err != nil {
			return false, "", err
		}
		if !dec.Allowed {
			return false, a.Visibility, nil
		}
		return true, "", nil
	default:
		return false, "private", nil
	}
}

// NewSpaceProvider builds the space.works@1 provider for Kind "article".
func NewSpaceProvider(st api.Store, following Following, entitlements entitlement.Evaluator) content.SpaceProvider {
	buildQuery := func(ctx context.Context, q content.SpaceQuery) (api.SpaceListQuery, error) {
		isOwner := q.ViewerAccountID != "" && q.ViewerAccountID == q.AuthorAccountID
		includeFollowers := false
		if !isOwner && q.ViewerAccountID != "" && following != nil {
			ok, err := following.IsFollowing(ctx, q.ViewerAccountID, q.AuthorAccountID)
			if err != nil {
				return api.SpaceListQuery{}, err
			}
			includeFollowers = ok
		}
		return api.SpaceListQuery{
			AuthorAccountID:    q.AuthorAccountID,
			IncludeFollowers:   includeFollowers,
			IncludeAllVisibles: isOwner,
			Query:              q.Query,
			Sort:               q.Sort,
			MinCreatedAt:       q.MinCreatedAt,
			YouthOnly:          q.YouthOnly,
			Limit:              q.Limit,
			CursorTime:         q.CursorTime,
			CursorID:           q.CursorID,
		}, nil
	}

	return content.SpaceProvider{
		Kind: "article",
		ListWorks: func(ctx context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error) {
			sq, err := buildQuery(ctx, q)
			if err != nil {
				return nil, false, err
			}
			rows, hasMore, err := st.ListSpaceArticles(ctx, sq)
			if err != nil {
				return nil, false, err
			}
			out := make([]content.WorkSummary, 0, len(rows))
			for _, row := range rows {
				out = append(out, toWorkSummary(row))
			}
			return out, hasMore, nil
		},
		CountWorks: func(ctx context.Context, q content.SpaceQuery) (int64, error) {
			sq, err := buildQuery(ctx, q)
			if err != nil {
				return 0, err
			}
			return st.CountSpaceArticles(ctx, sq)
		},
		ResolveWorks: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.WorkSummary, error) {
			articles, err := st.BatchGetArticles(ctx, ids)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.WorkSummary, len(articles))
			for id, art := range articles {
				allowed, _, err := canViewArticle(ctx, art, viewerAccountID, following, entitlements)
				if err != nil {
					return nil, err
				}
				if allowed {
					out[id] = toWorkSummary(art)
				}
			}
			return out, nil
		},
	}
}

// NewEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "article".
func NewEmbedResolver(st api.Store, following Following, entitlements entitlement.Evaluator) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: "article",
		BatchResolve: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.EmbedCard, error) {
			articles, err := st.BatchGetArticles(ctx, ids)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.EmbedCard, len(ids))
			for _, id := range ids {
				art, ok := articles[id]
				if !ok {
					out[id] = content.EmbedCard{
						Kind:      "article",
						ID:        id,
						Available: false,
						Reason:    "not_found",
					}
					continue
				}
				allowed, denyReason, err := canViewArticle(ctx, art, viewerAccountID, following, entitlements)
				if err != nil {
					return nil, err
				}
				if !allowed {
					out[id] = content.EmbedCard{
						Kind:      "article",
						ID:        id,
						Available: false,
						Reason:    denyReason,
					}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      "article",
					ID:        art.ArticleID,
					Title:     art.Title,
					Summary:   art.Summary,
					CoverURL:  art.Cover,
					AuthorUID: art.AuthorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewCommentTargetResolver builds the comments.targets@1 resolver for TargetType "article",
// populating ParagraphExists for paragraph-level annotation anchor validation.
func NewCommentTargetResolver(st api.Store, following Following, blocking BlockingRelations, entitlements entitlement.Evaluator) content.TargetResolver {
	return content.TargetResolver{
		TargetType: "article",
		Resolve: func(ctx context.Context, ref, viewerAccountID, _ string) (content.ResolvedTarget, bool, error) {
			articleID := strings.TrimSpace(ref)
			if articleID == "" {
				return content.ResolvedTarget{}, false, nil
			}
			art, err := st.GetArticle(ctx, articleID)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}

			accessible := true
			denyingReason := ""

			if blocking != nil && viewerAccountID != "" && viewerAccountID != art.AuthorAccountID {
				blocked, byOther, _, bErr := blocking.BlockRelations(ctx, viewerAccountID, art.AuthorAccountID, art.AuthorUID)
				if bErr != nil {
					return content.ResolvedTarget{}, false, bErr
				}
				if blocked || byOther {
					accessible = false
					denyingReason = "blocked"
				}
			}
			if accessible {
				allowed, reason, vErr := canViewArticle(ctx, art, viewerAccountID, following, entitlements)
				if vErr != nil {
					return content.ResolvedTarget{}, false, vErr
				}
				if !allowed {
					accessible = false
					denyingReason = reason
				}
			}

			paraSet := make(map[string]struct{}, len(art.Paragraphs))
			for _, p := range art.Paragraphs {
				if p.Hash != "" {
					paraSet[p.Hash] = struct{}{}
				}
			}

			return content.ResolvedTarget{
				TargetType:     "article",
				TargetID:       art.ArticleID,
				OwnerAccountID: art.AuthorAccountID,
				OwnerUID:       art.AuthorUID,
				Accessible:     accessible,
				DenyingReason:  denyingReason,
				Policy: content.CommentPolicy{
					Mode:          art.CommentPolicy.Mode,
					MinFollowDays: art.CommentPolicy.MinFollowDays,
				},
				ParagraphExists: func(hash string) bool {
					_, ok := paraSet[strings.TrimSpace(hash)]
					return ok
				},
			}, true, nil
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor writing articles-export.json.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "articles",
		Filename: "articles-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 hook deleting private/draft articles and subscriptions.
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "articles",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

// NewFeedSource builds the feed.sources@1 contributor for Kind "article".
func NewFeedSource(st api.Store) content.FeedSource {
	return content.FeedSource{
		Kind: "article",
		ListFeed: func(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			if st == nil || len(q.AuthorAccountIDs) == 0 {
				return []content.FeedItem{}, false, nil
			}
			rows, hasMore, err := st.ListFeedArticles(ctx, api.FeedListQuery{
				AuthorAccountIDs: q.AuthorAccountIDs,
				BeforeCreatedAt:  q.BeforeCreatedAt,
				BeforeID:         q.BeforeID,
				HasCursor:        q.HasCursor,
				Limit:            q.Limit,
			})
			if err != nil {
				return nil, false, err
			}
			out := make([]content.FeedItem, 0, len(rows))
			for _, art := range rows {
				out = append(out, content.FeedItem{
					Kind:            "article",
					ID:              art.ArticleID,
					Title:           art.Title,
					Summary:         art.Summary,
					CoverURL:        art.Cover,
					AuthorAccountID: art.AuthorAccountID,
					AuthorUID:       art.AuthorUID,
					Tags:            slices.Clone(art.Tags),
					CreatedAt:       art.CreatedAt,
					Extra: map[string]any{
						"articleId":          art.ArticleID,
						"wordCount":          art.WordCount,
						"readingTimeSeconds": art.ReadingTimeSeconds,
						"viewCount":          art.ViewCount,
						"visibility":         art.Visibility,
					},
				})
			}
			return out, hasMore, nil
		},
	}
}

// NewTagContentSource builds the tags.content-sources@1 contributor for Kind "article".
func NewTagContentSource(st api.Store) content.TagContentSource {
	return content.TagContentSource{
		Kind: "article",
		ListByTagIDs: func(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			if st == nil || len(q.TagIDs) == 0 {
				return []content.TagWorkItem{}, false, nil
			}
			rows, hasMore, err := st.ListArticlesByTagIDs(ctx, q)
			if err != nil {
				return nil, false, err
			}
			out := make([]content.TagWorkItem, 0, len(rows))
			for _, art := range rows {
				out = append(out, content.TagWorkItem{
					Kind:            "article",
					ID:              art.ArticleID,
					Title:           art.Title,
					Summary:         art.Summary,
					CoverURL:        art.Cover,
					AuthorAccountID: art.AuthorAccountID,
					AuthorUID:       art.AuthorUID,
					TagIDs:          slices.Clone(art.TagIDs),
					Popularity:      art.ViewCount,
					PublishedAt:     art.CreatedAt,
				})
			}
			return out, hasMore, nil
		},
		CountByTags: func(ctx context.Context, tagIDs []int64) (int64, error) {
			if st == nil || len(tagIDs) == 0 {
				return 0, nil
			}
			return st.CountArticlesByTagIDs(ctx, tagIDs)
		},
	}
}
