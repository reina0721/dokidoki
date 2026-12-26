// Package contributions implements cross-leaf passive contribution adapters for domains.circles:
// space.works@1, content.embed-resolvers@1, tags.content-sources@1, comments.targets@1,
// embed.metadata@1, dataexport.sources@1, accounts.cleanup@1, and feed.sources@1.
package contributions

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// UnifiedCommentTargetResolver optionally resolves unified circle-mounted articles on comments.targets@1.
type UnifiedCommentTargetResolver interface {
	ResolveCommentTarget(ctx context.Context, postRef, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error)
}

func firstMedia(keys []string) string {
	for _, k := range keys {
		if k != "" {
			return k
		}
	}
	return ""
}

func summarize(body string, maxRunes int) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

func toWorkSummary(p api.CirclePost) content.WorkSummary {
	return content.WorkSummary{
		Kind:            "circle_post",
		ID:              p.PostID,
		Title:           p.Title,
		Summary:         summarize(p.Body, 200),
		CoverURL:        firstMedia(p.MediaKeys),
		AuthorAccountID: p.AuthorAccountID,
		AuthorUID:       p.AuthorUID,
		Visibility:      "public",
		AgeRating:       "all",
		YouthApproved:   true,
		Popularity:      p.ReplyCount,
		CreatedAt:       p.CreatedAt,
		UpdatedAt:       p.UpdatedAt,
	}
}

func canViewPost(ctx context.Context, st api.Store, p api.CirclePost, circle api.Circle, viewerAccountID string) (bool, string, error) {
	if p.Status != api.PostStatusActive {
		return false, "not_active", nil
	}
	if circle.Status != api.CircleStatusActive {
		return false, "circle_not_active", nil
	}
	if circle.JoinMode == api.JoinModeInvitePrivate {
		if viewerAccountID == "" {
			return false, "private_circle", nil
		}
		_, isMember, err := st.GetMember(ctx, circle.CircleID, viewerAccountID)
		if err != nil {
			return false, "", err
		}
		if !isMember {
			return false, "private_circle", nil
		}
	}
	return true, "", nil
}

// NewSpaceProvider builds the space.works@1 provider for Kind "circle_post".
func NewSpaceProvider(st api.Store) content.SpaceProvider {
	toQuery := func(q content.SpaceQuery) api.SpacePostsQuery {
		return api.SpacePostsQuery{
			AuthorAccountID: q.AuthorAccountID,
			Query:           q.Query,
			Sort:            q.Sort,
			MinCreatedAt:    q.MinCreatedAt,
			Limit:           q.Limit,
			CursorTime:      q.CursorTime,
			CursorID:        q.CursorID,
		}
	}
	return content.SpaceProvider{
		Kind: "circle_post",
		ListWorks: func(ctx context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error) {
			rows, hasMore, err := st.ListSpacePosts(ctx, toQuery(q))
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
			return st.CountSpacePosts(ctx, toQuery(q))
		},
		ResolveWorks: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.WorkSummary, error) {
			posts, err := st.BatchGetPosts(ctx, ids)
			if err != nil {
				return nil, err
			}
			circleIDs := make([]string, 0, len(posts))
			seen := make(map[string]struct{}, len(posts))
			for _, p := range posts {
				if _, ok := seen[p.CircleID]; !ok {
					seen[p.CircleID] = struct{}{}
					circleIDs = append(circleIDs, p.CircleID)
				}
			}
			circles, err := st.BatchGetCircles(ctx, circleIDs)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.WorkSummary, len(posts))
			for id, p := range posts {
				c, ok := circles[p.CircleID]
				if !ok {
					continue
				}
				allowed, _, err := canViewPost(ctx, st, p, c, viewerAccountID)
				if err != nil {
					return nil, err
				}
				if allowed {
					out[id] = toWorkSummary(p)
				}
			}
			return out, nil
		},
	}
}

// NewCircleEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "circle".
func NewCircleEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: "circle",
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			circles, err := st.BatchGetCircles(ctx, ids)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.EmbedCard, len(ids))
			for _, id := range ids {
				c, ok := circles[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: "circle", ID: id, Available: false, Reason: "not_found"}
					continue
				}
				if c.Status != api.CircleStatusActive {
					out[id] = content.EmbedCard{Kind: "circle", ID: id, Available: false, Reason: "not_active"}
					continue
				}
				cover := c.Icon
				if cover == "" {
					cover = c.Banner
				}
				out[id] = content.EmbedCard{
					Kind:      "circle",
					ID:        c.CircleID,
					Title:     c.Name,
					Summary:   summarize(c.Description, 200),
					CoverURL:  cover,
					AuthorUID: c.OwnerUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewPostEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "circle_post".
func NewPostEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: "circle_post",
		BatchResolve: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.EmbedCard, error) {
			posts, err := st.BatchGetPosts(ctx, ids)
			if err != nil {
				return nil, err
			}
			circleIDs := make([]string, 0, len(posts))
			seen := make(map[string]struct{}, len(posts))
			for _, p := range posts {
				if _, ok := seen[p.CircleID]; !ok {
					seen[p.CircleID] = struct{}{}
					circleIDs = append(circleIDs, p.CircleID)
				}
			}
			circles, err := st.BatchGetCircles(ctx, circleIDs)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.EmbedCard, len(ids))
			for _, id := range ids {
				p, ok := posts[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: "circle_post", ID: id, Available: false, Reason: "not_found"}
					continue
				}
				c, ok := circles[p.CircleID]
				if !ok {
					out[id] = content.EmbedCard{Kind: "circle_post", ID: id, Available: false, Reason: "not_found"}
					continue
				}
				allowed, reason, err := canViewPost(ctx, st, p, c, viewerAccountID)
				if err != nil {
					return nil, err
				}
				if !allowed {
					out[id] = content.EmbedCard{Kind: "circle_post", ID: id, Available: false, Reason: reason}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      "circle_post",
					ID:        p.PostID,
					Title:     p.Title,
					Summary:   summarize(p.Body, 200),
					CoverURL:  firstMedia(p.MediaKeys),
					AuthorUID: p.AuthorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewCommentTargetResolver builds the comments.targets@1 resolver for TargetType "circle_post".
// It delegates unified circle-mounted articles to ArticleBoard first, falling back to legacy circle-posts.
func NewCommentTargetResolver(st api.Store, board UnifiedCommentTargetResolver, blocking BlockingRelations, clk clock.Source) content.TargetResolver {
	return content.TargetResolver{
		TargetType: "circle_post",
		Resolve: func(ctx context.Context, ref, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error) {
			postID := strings.TrimSpace(ref)
			if postID == "" {
				return content.ResolvedTarget{}, false, nil
			}
			if board != nil {
				resolved, found, err := board.ResolveCommentTarget(ctx, postID, viewerAccountID, unlockToken)
				if err != nil || found {
					return resolved, found, err
				}
			}
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			post, err := st.GetPost(ctx, postID)
			if errors.Is(err, api.ErrPostNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			circle, err := st.GetCircle(ctx, post.CircleID)
			if errors.Is(err, api.ErrCircleNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}

			accessible := true
			denyingReason := ""

			allowed, reason, err := canViewPost(ctx, st, post, circle, viewerAccountID)
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			if !allowed {
				accessible = false
				denyingReason = reason
			}

			if accessible && viewerAccountID != "" {
				ban, hasBan, bErr := st.ActiveBan(ctx, circle.CircleID, viewerAccountID, clock.Now(clk).UnixMilli())
				if bErr != nil {
					return content.ResolvedTarget{}, false, bErr
				}
				if hasBan {
					accessible = false
					if ban.Kind == api.BanKindBan {
						denyingReason = "circle_banned"
					} else {
						denyingReason = "circle_muted"
					}
				}
			}

			if accessible && blocking != nil && viewerAccountID != "" && viewerAccountID != post.AuthorAccountID {
				blocked, byOther, _, bErr := blocking.BlockRelations(ctx, viewerAccountID, post.AuthorAccountID, post.AuthorUID)
				if bErr != nil {
					return content.ResolvedTarget{}, false, bErr
				}
				if blocked || byOther {
					accessible = false
					denyingReason = "blocked"
				}
			}

			policyMode := "open"
			if post.Locked {
				policyMode = "closed"
			}

			return content.ResolvedTarget{
				TargetType:     "circle_post",
				TargetID:       post.PostID,
				OwnerAccountID: post.AuthorAccountID,
				OwnerUID:       post.AuthorUID,
				Accessible:     accessible,
				DenyingReason:  denyingReason,
				Policy:         content.CommentPolicy{Mode: policyMode},
			}, true, nil
		},
	}
}

// NewCircleEmbedMetadataProvider builds the embed.metadata@1 provider for Kind "circle".
func NewCircleEmbedMetadataProvider(st api.Store) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: "circle",
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			circleRef := strings.TrimSpace(ref)
			if circleRef == "" {
				return content.EmbedMetadata{}, false, nil
			}
			c, err := st.GetCircle(ctx, circleRef)
			if errors.Is(err, api.ErrCircleNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			if c.Status != api.CircleStatusActive || c.JoinMode == api.JoinModeInvitePrivate {
				return content.EmbedMetadata{}, false, nil
			}
			thumb := c.Banner
			if thumb == "" {
				thumb = c.Icon
			}
			return content.EmbedMetadata{
				Kind:          "circle",
				ID:            c.CircleID,
				CanonicalPath: "/circles/" + c.CircleID,
				Title:         c.Name,
				Description:   summarize(c.Description, 200),
				ThumbnailURL:  thumb,
				OEmbedType:    "link",
				PublishedAt:   c.CreatedAt,
			}, true, nil
		},
	}
}

// NewPostEmbedMetadataProvider builds the embed.metadata@1 provider for Kind "circle_post".
func NewPostEmbedMetadataProvider(st api.Store) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: "circle_post",
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			postID := strings.TrimSpace(ref)
			if postID == "" {
				return content.EmbedMetadata{}, false, nil
			}
			p, err := st.GetPost(ctx, postID)
			if errors.Is(err, api.ErrPostNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			if p.Status != api.PostStatusActive {
				return content.EmbedMetadata{}, false, nil
			}
			c, err := st.GetCircle(ctx, p.CircleID)
			if errors.Is(err, api.ErrCircleNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			if c.Status != api.CircleStatusActive || c.JoinMode == api.JoinModeInvitePrivate {
				return content.EmbedMetadata{}, false, nil
			}
			return content.EmbedMetadata{
				Kind:          "circle_post",
				ID:            p.PostID,
				CanonicalPath: "/circle-posts/" + p.PostID,
				Title:         p.Title,
				Description:   summarize(p.Body, 200),
				ThumbnailURL:  firstMedia(p.MediaKeys),
				OEmbedType:    "rich",
				PublishedAt:   p.CreatedAt,
			}, true, nil
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor writing circles-export.json.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "circles",
		Filename: "circles-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 hook for domains.circles.
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "circles",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

// NewFeedSource builds the feed.sources@1 contributor for Kind "post", reusing api.Store.ListFeedPosts.
func NewFeedSource(st api.Store) content.FeedSource {
	return content.FeedSource{
		Kind: "post",
		ListFeed: func(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			if st == nil || len(q.AuthorAccountIDs) == 0 {
				return []content.FeedItem{}, false, nil
			}
			items, hasMore, err := st.ListFeedPosts(ctx, q)
			if err != nil {
				return nil, false, err
			}
			for i := range items {
				items[i].Kind = "post"
			}
			return items, hasMore, nil
		},
	}
}

// NewTagContentSource builds the tags.content-sources@1 contributor for Kind "post".
func NewTagContentSource(st api.Store) content.TagContentSource {
	return content.TagContentSource{
		Kind: "post",
		ListByTagIDs: func(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			if st == nil || len(q.TagIDs) == 0 {
				return []content.TagWorkItem{}, false, nil
			}
			rows, hasMore, err := st.ListPostsByTagIDs(ctx, q)
			if err != nil {
				return nil, false, err
			}
			out := make([]content.TagWorkItem, 0, len(rows))
			for _, p := range rows {
				out = append(out, content.TagWorkItem{
					Kind:            "post",
					ID:              p.PostID,
					Title:           p.Title,
					Summary:         summarize(p.Body, 200),
					CoverURL:        firstMedia(p.MediaKeys),
					AuthorAccountID: p.AuthorAccountID,
					AuthorUID:       p.AuthorUID,
					TagIDs:          slices.Clone(p.TagIDs),
					Popularity:      p.ReplyCount + p.LikeCount,
					PublishedAt:     p.CreatedAt,
				})
			}
			return out, hasMore, nil
		},
		CountByTags: func(ctx context.Context, tagIDs []int64) (int64, error) {
			if st == nil || len(tagIDs) == 0 {
				return 0, nil
			}
			return st.CountPostsByTagIDs(ctx, tagIDs)
		},
	}
}

// NewSearchSource builds the search.sources@1 fallback contributor for legacy circle-posts (Kind "post").
func NewSearchSource(st api.Store) content.SearchSource {
	return content.SearchSource{
		Kind: "post",
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if st == nil {
				return []content.SearchItem{}, nil
			}
			return st.SearchLocalPosts(ctx, q)
		},
	}
}

// NewModerationTarget builds the moderation.targets@1 contributor for legacy circle-posts (TargetType "circle_post").
func NewModerationTarget(st api.Store) content.ModerationTarget {
	return content.ModerationTarget{
		TargetType: "circle_post",
		Snapshot: func(ctx context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			if st == nil {
				return content.ModerationSnapshot{}, false, nil
			}
			return st.ModerationSnapshot(ctx, targetID)
		},
		Remove: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrPostNotFound
			}
			return st.ModerationRemove(ctx, targetID, moderatorID, reason)
		},
		Restore: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrPostNotFound
			}
			return st.ModerationRestore(ctx, targetID, moderatorID, reason)
		},
	}
}
