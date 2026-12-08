// Package contributions implements cross-leaf passive contribution adapters for
// domains.visualworks across comments, space, embeds, feeds, search, tags,
// moderation, oEmbed metadata, data export, and account cleanup.
package contributions

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/visibility"
)

const WorkKindVisualWork = "visual_work"

// ProfileCard structurally matches profiles.cards@1.0.0.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// ProfileCards structurally matches profiles.cards@1.0.0.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

func summarize(body string, maxRunes int) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

func coverKeyOf(w api.VisualWork) string {
	if w.CoverKey != "" {
		return w.CoverKey
	}
	if len(w.Pages) > 0 {
		return w.Pages[0].AssetKey
	}
	return ""
}

func toWorkSummary(w api.VisualWork) content.WorkSummary {
	return content.WorkSummary{
		Kind:            WorkKindVisualWork,
		ID:              w.WorkID,
		Title:           w.Title,
		Summary:         summarize(w.Description, 200),
		CoverURL:        coverKeyOf(w),
		AuthorAccountID: w.AuthorAccountID,
		AuthorUID:       w.AuthorUID,
		Visibility:      w.Visibility,
		AgeRating:       w.AgeRating,
		YouthApproved:   w.YouthPoolApproved && w.SensitivityRating != api.SensitivitySensitiveMask,
		Popularity:      w.LikeCount + w.ViewCount + w.CommentCount,
		CreatedAt:       w.CreatedAt,
		UpdatedAt:       w.UpdatedAt,
	}
}

// NewSpaceProvider builds the space.works@1 provider for Kind "visual_work".
func NewSpaceProvider(st api.Store, chk visibility.Checker) content.SpaceProvider {
	buildQuery := func(ctx context.Context, q content.SpaceQuery) (api.SpaceListQuery, error) {
		isOwner := q.ViewerAccountID != "" && q.ViewerAccountID == q.AuthorAccountID
		includeFollowers := false
		if !isOwner && q.ViewerAccountID != "" && chk.Following != nil {
			ok, err := chk.Following.IsFollowing(ctx, q.ViewerAccountID, q.AuthorAccountID)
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
		Kind: WorkKindVisualWork,
		ListWorks: func(ctx context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error) {
			if st == nil {
				return []content.WorkSummary{}, false, nil
			}
			if q.ViewerAccountID != "" && q.ViewerAccountID != q.AuthorAccountID {
				blocked, err := chk.IsBlockedBetween(ctx, q.ViewerAccountID, q.AuthorAccountID, 0)
				if err != nil {
					return nil, false, err
				}
				if blocked {
					return []content.WorkSummary{}, false, nil
				}
			}
			sq, err := buildQuery(ctx, q)
			if err != nil {
				return nil, false, err
			}
			rows, hasMore, err := st.ListSpaceWorks(ctx, sq)
			if err != nil {
				return nil, false, err
			}
			out := make([]content.WorkSummary, 0, len(rows))
			for _, w := range rows {
				out = append(out, toWorkSummary(w))
			}
			return out, hasMore, nil
		},
		CountWorks: func(ctx context.Context, q content.SpaceQuery) (int64, error) {
			if st == nil {
				return 0, nil
			}
			sq, err := buildQuery(ctx, q)
			if err != nil {
				return 0, err
			}
			return st.CountSpaceWorks(ctx, sq)
		},
		ResolveWorks: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.WorkSummary, error) {
			if st == nil || len(ids) == 0 {
				return map[string]content.WorkSummary{}, nil
			}
			byID, err := st.BatchGetWorks(ctx, ids)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.WorkSummary, len(byID))
			for id, w := range byID {
				allowed, _, err := chk.CanView(ctx, viewerAccountID, w, false)
				if err != nil {
					return nil, err
				}
				if allowed {
					out[id] = toWorkSummary(w)
				}
			}
			return out, nil
		},
	}
}

// NewEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "visual_work".
func NewEmbedResolver(st api.Store, chk visibility.Checker) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: WorkKindVisualWork,
		BatchResolve: func(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.EmbedCard, error) {
			out := make(map[string]content.EmbedCard, len(ids))
			if st == nil || len(ids) == 0 {
				return out, nil
			}
			byID, err := st.BatchGetWorks(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				w, ok := byID[id]
				if !ok {
					out[id] = content.EmbedCard{
						Kind:      WorkKindVisualWork,
						ID:        id,
						Available: false,
						Reason:    "not_found",
					}
					continue
				}
				allowed, reason, err := chk.CanView(ctx, viewerAccountID, w, false)
				if err != nil {
					return nil, err
				}
				if !allowed {
					out[id] = content.EmbedCard{
						Kind:      WorkKindVisualWork,
						ID:        id,
						Available: false,
						Reason:    reason,
					}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      WorkKindVisualWork,
					ID:        w.WorkID,
					Title:     w.Title,
					Summary:   summarize(w.Description, 200),
					CoverURL:  coverKeyOf(w),
					AuthorUID: w.AuthorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewCommentTargetResolver builds the comments.targets@1 resolver for TargetType "visual_work".
func NewCommentTargetResolver(st api.Store, chk visibility.Checker) content.TargetResolver {
	return content.TargetResolver{
		TargetType: WorkKindVisualWork,
		Resolve: func(ctx context.Context, ref, viewerAccountID, _ string) (content.ResolvedTarget, bool, error) {
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			workID := strings.TrimSpace(ref)
			if workID == "" {
				return content.ResolvedTarget{}, false, nil
			}
			w, err := st.GetWork(ctx, workID)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			allowed, reason, err := chk.CanView(ctx, viewerAccountID, w, false)
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			mode := w.CommentPolicy.Mode
			if mode == "" {
				mode = api.CommentPolicyOpen
			}
			return content.ResolvedTarget{
				TargetType:     WorkKindVisualWork,
				TargetID:       w.WorkID,
				OwnerAccountID: w.AuthorAccountID,
				OwnerUID:       w.AuthorUID,
				Accessible:     allowed,
				DenyingReason:  reason,
				Policy: content.CommentPolicy{
					Mode:          mode,
					MinFollowDays: w.CommentPolicy.MinFollowDays,
				},
			}, true, nil
		},
	}
}

// NewFeedSource builds the feed.sources@1 contributor for Kind "visual_work".
func NewFeedSource(st api.Store) content.FeedSource {
	return content.FeedSource{
		Kind: WorkKindVisualWork,
		ListFeed: func(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			if st == nil || len(q.AuthorAccountIDs) == 0 {
				return []content.FeedItem{}, false, nil
			}
			rows, hasMore, err := st.ListFeedWorks(ctx, q)
			if err != nil {
				return nil, false, err
			}
			out := make([]content.FeedItem, 0, len(rows))
			for _, w := range rows {
				out = append(out, content.FeedItem{
					Kind:            WorkKindVisualWork,
					ID:              w.WorkID,
					Title:           w.Title,
					Summary:         summarize(w.Description, 200),
					CoverURL:        coverKeyOf(w),
					AuthorAccountID: w.AuthorAccountID,
					AuthorUID:       w.AuthorUID,
					Tags:            slices.Clone(w.Topics),
					CreatedAt:       w.CreatedAt,
					Extra: map[string]any{
						"workId":            w.WorkID,
						"workKind":          w.Kind,
						"pageCount":         w.PageCount,
						"seriesId":          w.SeriesID,
						"sensitivityRating": w.SensitivityRating,
						"aigcDeclaration":   w.AIGCDeclaration,
						"primaryColorHex":   w.PrimaryColorHex,
						"visibility":        w.Visibility,
					},
				})
			}
			return out, hasMore, nil
		},
	}
}

// NewSearchSource builds the search.sources@1 contributor for Kind "visual_work".
func NewSearchSource(st api.Store) content.SearchSource {
	return content.SearchSource{
		Kind: WorkKindVisualWork,
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if st == nil {
				return []content.SearchItem{}, nil
			}
			rows, err := st.SearchLocalWorks(ctx, q)
			if err != nil {
				return nil, err
			}
			out := make([]content.SearchItem, 0, len(rows))
			for _, w := range rows {
				out = append(out, content.SearchItem{
					Kind:            WorkKindVisualWork,
					ID:              w.WorkID,
					Title:           w.Title,
					Snippet:         summarize(w.Description, 200),
					CoverURL:        coverKeyOf(w),
					AuthorAccountID: w.AuthorAccountID,
					AuthorUID:       w.AuthorUID,
					Partition:       w.Kind,
					Tags:            slices.Clone(w.Topics),
					Views:           w.ViewCount,
					FavoriteCount:   w.LikeCount,
					PublishedAt:     w.CreatedAt,
				})
			}
			return out, nil
		},
	}
}

// NewTagContentSource builds the tags.content-sources@1 contributor for Kind "visual_work".
func NewTagContentSource(st api.Store) content.TagContentSource {
	return content.TagContentSource{
		Kind: WorkKindVisualWork,
		ListByTagIDs: func(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			if st == nil || len(q.TagIDs) == 0 {
				return []content.TagWorkItem{}, false, nil
			}
			rows, hasMore, err := st.ListWorksByTagIDs(ctx, q)
			if err != nil {
				return nil, false, err
			}
			out := make([]content.TagWorkItem, 0, len(rows))
			for _, w := range rows {
				out = append(out, content.TagWorkItem{
					Kind:            WorkKindVisualWork,
					ID:              w.WorkID,
					Title:           w.Title,
					Summary:         summarize(w.Description, 200),
					CoverURL:        coverKeyOf(w),
					AuthorAccountID: w.AuthorAccountID,
					AuthorUID:       w.AuthorUID,
					TagIDs:          slices.Clone(w.TagIDs),
					Popularity:      w.LikeCount + w.ViewCount + w.CommentCount,
					PublishedAt:     w.CreatedAt,
				})
			}
			return out, hasMore, nil
		},
		CountByTags: func(ctx context.Context, tagIDs []int64) (int64, error) {
			if st == nil || len(tagIDs) == 0 {
				return 0, nil
			}
			return st.CountWorksByTagIDs(ctx, tagIDs)
		},
	}
}

// NewModerationTarget builds the moderation.targets@1 contributor for TargetType "visual_work".
func NewModerationTarget(st api.Store) content.ModerationTarget {
	return content.ModerationTarget{
		TargetType: WorkKindVisualWork,
		Snapshot: func(ctx context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			if st == nil {
				return content.ModerationSnapshot{}, false, nil
			}
			w, err := st.GetWork(ctx, strings.TrimSpace(targetID))
			if errors.Is(err, api.ErrNotFound) {
				return content.ModerationSnapshot{}, false, nil
			}
			if err != nil {
				return content.ModerationSnapshot{}, false, err
			}
			mediaKeys := make([]string, 0, len(w.Pages)+1)
			if w.CoverKey != "" {
				mediaKeys = append(mediaKeys, w.CoverKey)
			}
			for _, p := range w.Pages {
				if p.AssetKey != "" && !slices.Contains(mediaKeys, p.AssetKey) {
					mediaKeys = append(mediaKeys, p.AssetKey)
				}
			}
			return content.ModerationSnapshot{
				TargetType:      WorkKindVisualWork,
				TargetID:        w.WorkID,
				AuthorAccountID: w.AuthorAccountID,
				AuthorUID:       w.AuthorUID,
				Title:           w.Title,
				Body:            w.Description,
				MediaKeys:       mediaKeys,
				Status:          w.Status,
				CreatedAt:       w.CreatedAt,
			}, true, nil
		},
		Remove: func(ctx context.Context, targetID, _, reason string) error {
			if st == nil {
				return nil
			}
			return st.ModerationRemoveWork(ctx, strings.TrimSpace(targetID), strings.TrimSpace(reason), 0)
		},
		Restore: func(ctx context.Context, targetID, _, _ string) error {
			if st == nil {
				return nil
			}
			return st.ModerationRestoreWork(ctx, strings.TrimSpace(targetID), 0)
		},
	}
}

// NewEmbedMetadataProvider builds the embed.metadata@1 contributor for Kind "visual_work".
func NewEmbedMetadataProvider(st api.Store, profiles ProfileCards) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: WorkKindVisualWork,
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			if st == nil {
				return content.EmbedMetadata{}, false, nil
			}
			workID := strings.TrimSpace(ref)
			if workID == "" {
				return content.EmbedMetadata{}, false, nil
			}
			w, err := st.GetWork(ctx, workID)
			if errors.Is(err, api.ErrNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			if w.Status != api.StatusPublished || w.Visibility != api.VisibilityPublic {
				return content.EmbedMetadata{}, false, nil
			}
			authorName := ""
			if profiles != nil && w.AuthorAccountID != "" {
				if cards, cErr := profiles.BatchByAccountIDs(ctx, []string{w.AuthorAccountID}); cErr == nil {
					if c, ok := cards[w.AuthorAccountID]; ok {
						if c.Nickname != "" {
							authorName = c.Nickname
						} else {
							authorName = c.Username
						}
					}
				}
			}
			width, height := 0, 0
			if len(w.Pages) > 0 {
				width, height = w.Pages[0].Width, w.Pages[0].Height
			}
			authorPath := ""
			if w.AuthorUID > 0 {
				authorPath = "/users/" + strconv.FormatInt(w.AuthorUID, 10)
			}
			return content.EmbedMetadata{
				Kind:          WorkKindVisualWork,
				ID:            w.WorkID,
				CanonicalPath: "/visual-works/" + w.WorkID,
				Title:         w.Title,
				Description:   summarize(w.Description, 200),
				AuthorName:    authorName,
				AuthorPath:    authorPath,
				ThumbnailURL:  coverKeyOf(w),
				Width:         width,
				Height:        height,
				OEmbedType:    "photo",
				PublishedAt:   w.CreatedAt,
			}, true, nil
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor writing visualworks-export.json.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "visualworks",
		Filename: "visualworks-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"works":[],"series":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for visualworks anonymization.
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "visualworks",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}
