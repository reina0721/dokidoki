// Package contributions implements cross-leaf passive contribution adapters for domains.articles
// (space.works@1, content.embed-resolvers@1, embed.metadata@1, tags.content-sources@1,
// comments.targets@1, search.sources@1, moderation.targets@1, studio.publish-hooks@1,
// syndication.sources@1, risk.rollback-hooks@1, dataexport.sources@1, accounts.cleanup@1, feed.sources@1).
package contributions

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
)

// Following structurally matches relationships.following@1.
type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// CircleVenue structurally matches circles.venue@1.
type CircleVenue interface {
	InspectVenueAndValidateFlair(ctx context.Context, circleRef, actorAccountID, flairID string, rawValues map[string]string, now int64) (domain.CircleVenueAccess, error)
}

func toWorkSummary(a api.Article) content.WorkSummary {
	return content.WorkSummary{
		Kind:            "article",
		ID:              a.ArticleID,
		ShortCode:       a.ShortCode,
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

func canViewArticle(
	ctx context.Context,
	a api.Article,
	viewerAccountID string,
	following Following,
	entitlements entitlement.Evaluator,
	venue CircleVenue,
) (bool, string, error) {
	isOwner := viewerAccountID != "" && (viewerAccountID == a.AuthorAccountID || slices.Contains(a.CollaboratorAccountIDs, viewerAccountID))
	if a.Status != api.StatusPublished {
		return false, "not_published", nil
	}
	if isOwner {
		return true, "", nil
	}
	switch a.Visibility {
	case api.VisibilityPublic, api.VisibilityUnlisted:
		return true, "", nil
	case api.VisibilityCircleMembersOnly:
		if viewerAccountID == "" || a.CircleID == "" || venue == nil {
			return false, "circle_members_only", nil
		}
		va, err := venue.InspectVenueAndValidateFlair(ctx, a.CircleID, viewerAccountID, "", nil, 0)
		if err != nil {
			return false, "", err
		}
		if !va.Found || va.Status != "active" || !va.IsMember || va.IsBanned {
			return false, "circle_members_only", nil
		}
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
	case api.VisibilityPassword:
		return false, "password_required", nil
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
func NewSpaceProvider(st api.Store, following Following, entitlements entitlement.Evaluator, venue ...CircleVenue) content.SpaceProvider {
	var cv CircleVenue
	if len(venue) > 0 {
		cv = venue[0]
	}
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
				allowed, _, err := canViewArticle(ctx, art, viewerAccountID, following, entitlements, cv)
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
func NewEmbedResolver(st api.Store, following Following, entitlements entitlement.Evaluator, venue ...CircleVenue) content.EmbedResolver {
	var cv CircleVenue
	if len(venue) > 0 {
		cv = venue[0]
	}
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
				allowed, denyReason, err := canViewArticle(ctx, art, viewerAccountID, following, entitlements, cv)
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

// NewAnthologyEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "anthology".
func NewAnthologyEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: "anthology",
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			if st == nil {
				return map[string]content.EmbedCard{}, nil
			}
			anths, err := st.BatchGetAnthologies(ctx, ids)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.EmbedCard, len(ids))
			for _, id := range ids {
				a, ok := anths[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: "anthology", ID: id, Available: false, Reason: "not_found"}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      "anthology",
					ID:        a.AnthologyID,
					Title:     a.Title,
					Summary:   a.Description,
					CoverURL:  a.Cover,
					AuthorUID: a.OwnerUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewCommentTargetResolverForType builds a comments.targets@1 resolver for targetType ("article" or "post")
// normalizing onto canonical TargetType="article", TargetID=art.ArticleID with BlockExists, ParagraphExists,
// and out-of-tx OnCommentCommitted hooks.
func NewCommentTargetResolverForType(
	targetType string,
	st api.Store,
	following Following,
	blocking BlockingRelations,
	entitlements entitlement.Evaluator,
	unlockVerify func(token, articleID, passwordHash string, now int64) bool,
	venue ...CircleVenue,
) content.TargetResolver {
	var cv CircleVenue
	if len(venue) > 0 {
		cv = venue[0]
	}
	return content.TargetResolver{
		TargetType: targetType,
		Resolve: func(ctx context.Context, ref, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error) {
			articleRef := strings.TrimSpace(ref)
			if articleRef == "" || st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			art, err := st.GetArticle(ctx, articleRef)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}

			accessible := true
			denyingReason := ""
			isOwner := viewerAccountID != "" && (viewerAccountID == art.AuthorAccountID || slices.Contains(art.CollaboratorAccountIDs, viewerAccountID))

			if blocking != nil && viewerAccountID != "" && !isOwner {
				blocked, byOther, _, bErr := blocking.BlockRelations(ctx, viewerAccountID, art.AuthorAccountID, art.AuthorUID)
				if bErr != nil {
					return content.ResolvedTarget{}, false, bErr
				}
				if blocked || byOther {
					accessible = false
					denyingReason = "blocked"
				}
			}
			if accessible && art.CircleID != "" && cv != nil && !isOwner {
				va, vErr := cv.InspectVenueAndValidateFlair(ctx, art.CircleID, viewerAccountID, "", nil, 0)
				if vErr != nil {
					return content.ResolvedTarget{}, false, vErr
				}
				if va.Found {
					if va.Status != "active" {
						accessible = false
						denyingReason = "circle_not_active"
					} else if va.IsBanned {
						accessible = false
						denyingReason = "circle_banned"
					} else if va.IsMuted {
						accessible = false
						denyingReason = "circle_muted"
					} else if (va.JoinMode == "invite_private" || art.Visibility == api.VisibilityCircleMembersOnly) && !va.IsMember {
						accessible = false
						denyingReason = "private_circle"
					}
				}
			}
			if accessible {
				if art.Visibility == api.VisibilityPassword && !isOwner {
					if unlockVerify == nil || !unlockVerify(unlockToken, art.ArticleID, art.PasswordHash, 0) {
						accessible = false
						denyingReason = "password_required"
					}
				} else {
					allowed, reason, vErr := canViewArticle(ctx, art, viewerAccountID, following, entitlements, cv)
					if vErr != nil {
						return content.ResolvedTarget{}, false, vErr
					}
					if !allowed {
						accessible = false
						denyingReason = reason
					}
				}
			}

			policyMode := art.CommentPolicy.Mode
			if policyMode == "" {
				policyMode = api.CommentPolicyOpen
			}
			if art.CircleLocked {
				policyMode = api.CommentPolicyClosed
			}

			paraSet := make(map[string]struct{}, len(art.Paragraphs))
			blockSet := make(map[string]struct{}, len(art.ASTBlocks)+len(art.Paragraphs))
			for _, p := range art.Paragraphs {
				if p.Hash != "" {
					paraSet[p.Hash] = struct{}{}
				}
				if p.BlockID != "" {
					blockSet[p.BlockID] = struct{}{}
				}
			}
			for _, b := range art.ASTBlocks {
				if b.ID != "" {
					blockSet[b.ID] = struct{}{}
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
					Mode:          policyMode,
					MinFollowDays: art.CommentPolicy.MinFollowDays,
				},
				ParagraphExists: func(hash string) bool {
					_, ok := paraSet[strings.TrimSpace(hash)]
					return ok
				},
				BlockExists: func(blockID string) bool {
					_, ok := blockSet[strings.TrimSpace(blockID)]
					return ok
				},
				OnCommentCommitted: func(cbCtx context.Context, ev content.CommentCommitEvent) {
					_ = st.ApplyCommentCommit(cbCtx, ev, 1.5)
				},
			}, true, nil
		},
	}
}

// NewCommentTargetResolver builds the primary comments.targets@1 resolver for TargetType "article".
func NewCommentTargetResolver(st api.Store, following Following, blocking BlockingRelations, entitlements entitlement.Evaluator) content.TargetResolver {
	return NewCommentTargetResolverForType("article", st, following, blocking, entitlements, nil)
}

// NewArticleEmbedMetadataProvider builds the embed.metadata@1 provider for Kind "article".
func NewArticleEmbedMetadataProvider(st api.Store) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: "article",
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			if st == nil || strings.TrimSpace(ref) == "" {
				return content.EmbedMetadata{}, false, nil
			}
			art, err := st.GetArticle(ctx, ref)
			if errors.Is(err, api.ErrNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			if art.Status != api.StatusPublished ||
				(art.Visibility != api.VisibilityPublic && art.Visibility != api.VisibilityUnlisted) {
				return content.EmbedMetadata{}, false, nil
			}
			canonID := art.ShortCode
			if canonID == "" {
				canonID = art.ArticleID
			}
			pubAt := art.PublishedAt
			if pubAt == 0 {
				pubAt = art.CreatedAt
			}
			return content.EmbedMetadata{
				Kind:          "article",
				ID:            art.ArticleID,
				CanonicalPath: "/articles/" + canonID,
				Title:         art.Title,
				Description:   art.Summary,
				ThumbnailURL:  art.Cover,
				OEmbedType:    "rich",
				PublishedAt:   pubAt,
			}, true, nil
		},
	}
}

// NewAnthologyEmbedMetadataProvider builds the embed.metadata@1 provider for Kind "anthology".
func NewAnthologyEmbedMetadataProvider(st api.Store) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: "anthology",
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			if st == nil || strings.TrimSpace(ref) == "" {
				return content.EmbedMetadata{}, false, nil
			}
			anth, err := st.GetAnthology(ctx, strings.TrimSpace(ref))
			if errors.Is(err, api.ErrAnthologyNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			return content.EmbedMetadata{
				Kind:          "anthology",
				ID:            anth.AnthologyID,
				CanonicalPath: "/anthologies/" + anth.AnthologyID,
				Title:         anth.Title,
				Description:   anth.Description,
				ThumbnailURL:  anth.Cover,
				OEmbedType:    "link",
				PublishedAt:   anth.CreatedAt,
			}, true, nil
		},
	}
}

// NewSearchSource builds the search.sources@1 fallback contributor for Kind "article".
func NewSearchSource(st api.Store) content.SearchSource {
	return content.SearchSource{
		Kind: "article",
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if st == nil {
				return []content.SearchItem{}, nil
			}
			return st.SearchLocalArticles(ctx, q)
		},
	}
}

// NewModerationTarget builds the moderation.targets@1 contributor for TargetType "article".
func NewModerationTarget(st api.Store) content.ModerationTarget {
	return content.ModerationTarget{
		TargetType: "article",
		Snapshot: func(ctx context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			if st == nil {
				return content.ModerationSnapshot{}, false, nil
			}
			return st.ModerationSnapshot(ctx, targetID)
		},
		Remove: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrNotFound
			}
			return st.ModerationRemove(ctx, targetID, moderatorID, reason)
		},
		Restore: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrNotFound
			}
			return st.ModerationRestore(ctx, targetID, moderatorID, reason)
		},
	}
}

// NewPublishHook builds the studio.publish-hooks@1 scheduled publishing hook for Kind "article".
func NewPublishHook(st api.Store) content.PublishHook {
	proc := richtext.New()
	return content.PublishHook{
		Kind: "article",
		Publish: func(ctx context.Context, authorAccountID, targetID string, _ []byte, now int64) (string, error) {
			if st == nil {
				return "", api.ErrNotFound
			}
			art, draft, err := st.GetWorkingDraft(ctx, targetID, authorAccountID)
			if err != nil {
				return "", err
			}
			if art.Status == api.StatusPublished && !art.HasUnpublishedDraft {
				return art.ArticleID, nil
			}
			compiled, err := proc.Process(richtext.Input{
				Format:       draft.Format,
				Markdown:     draft.Markdown,
				ASTBlocks:    draft.ASTBlocks,
				PrevBlocks:   art.ASTBlocks,
				EmbeddedRefs: draft.EmbeddedRefs,
			})
			if err != nil {
				return "", err
			}
			pubStatus := api.StatusPublished
			title := draft.Title
			subtitle := draft.Subtitle
			summary := draft.Summary
			cover := draft.Cover
			part := draft.Partition
			subPart := draft.SubPartition
			circleID := draft.CircleID
			flairID := draft.FlairID
			circleOnly := draft.CircleOnly
			vis := draft.Visibility
			pw := draft.PasswordHash
			tier := draft.RequiredTierID
			trial := draft.IsTrialPreview
			promo := draft.ContainsCommercialPromotion
			disc := draft.DisclosureLabel
			ar := draft.AgeRating
			cp := draft.CommentPolicy
			updated, err := st.UpdateArticle(ctx, api.UpdateArticleInput{
				ArticleID:                   art.ArticleID,
				ActorAccountID:              authorAccountID,
				Title:                       &title,
				Subtitle:                    &subtitle,
				Summary:                     &summary,
				Cover:                       &cover,
				Format:                      &compiled.Format,
				Markdown:                    &compiled.Markdown,
				ASTBlocks:                   compiled.ASTBlocks,
				ASTBlocksSet:                true,
				SanitizedHTML:               &compiled.SanitizedHTML,
				WordCount:                   &compiled.WordCount,
				ReadingTimeSeconds:          &compiled.ReadingTimeSeconds,
				TOC:                         compiled.TOC,
				Paragraphs:                  compiled.Paragraphs,
				PaywallAfterBlockID:         &compiled.PaywallAfterBlockID,
				EmbeddedRefs:                compiled.EmbeddedRefs,
				ImageKeys:                   compiled.ImageKeys,
				HasMath:                     &compiled.HasMath,
				HasCode:                     &compiled.HasCode,
				ContentUpdated:              true,
				Partition:                   &part,
				SubPartition:                &subPart,
				Tags:                        draft.Tags,
				TagsSet:                     true,
				TagIDs:                      draft.TagIDs,
				TagIDsSet:                   true,
				CircleID:                    &circleID,
				FlairID:                     &flairID,
				TemplateValues:              draft.TemplateValues,
				TemplateValuesSet:           true,
				CircleOnly:                  &circleOnly,
				Visibility:                  &vis,
				PasswordHash:                &pw,
				RequiredTierID:              &tier,
				IsTrialPreview:              &trial,
				ContainsCommercialPromotion: &promo,
				DisclosureLabel:             &disc,
				Status:                      &pubStatus,
				AgeRating:                   &ar,
				CommentPolicy:               &cp,
				ChangeSummary:               draft.ChangeSummary,
				ClearWorkingDraft:           true,
				Now:                         now,
			})
			if err != nil {
				return "", err
			}
			return updated.ArticleID, nil
		},
	}
}

// NewSyndicationSource builds a syndication.sources@1 contributor for scope ("user", "anthology", or "circle").
func NewSyndicationSource(scope string, st api.Store) content.SyndicationSource {
	return content.SyndicationSource{
		Scope: scope,
		Fetch: func(ctx context.Context, ref string, limit int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error) {
			if st == nil {
				return content.SyndicationFeedMeta{}, nil, false, nil
			}
			return st.FetchSyndication(ctx, scope, ref, limit)
		},
	}
}

// NewRollbackHook builds the risk.rollback-hooks@1 counter rollback hook for Kind "article".
func NewRollbackHook(st api.Store) content.CounterRollbackHook {
	return content.CounterRollbackHook{
		Kind: "article",
		Rollback: func(ctx context.Context, targetID string, delta int64, _ string) error {
			if st == nil {
				return nil
			}
			return st.RollbackViews(ctx, targetID, delta)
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
					ShortCode:       art.ShortCode,
					Title:           art.Title,
					Summary:         art.Summary,
					CoverURL:        art.Cover,
					AuthorAccountID: art.AuthorAccountID,
					AuthorUID:       art.AuthorUID,
					Partition:       art.Partition,
					Tags:            slices.Clone(art.Tags),
					CreatedAt:       art.CreatedAt,
					Extra: map[string]any{
						"articleId":          art.ArticleID,
						"articleNo":          art.ArticleNo,
						"shortCode":          art.ShortCode,
						"circleId":           art.CircleID,
						"flairId":            art.FlairID,
						"wordCount":          art.WordCount,
						"readingTimeSeconds": art.ReadingTimeSeconds,
						"viewCount":          art.ViewCount,
						"replyCount":         art.ReplyCount,
						"likeCount":          art.LikeCount,
						"hasMath":            art.HasMath,
						"hasCode":            art.HasCode,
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
					ShortCode:       art.ShortCode,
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
