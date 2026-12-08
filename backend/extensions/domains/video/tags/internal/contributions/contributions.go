// Package contributions implements cross-leaf passive contribution adapters for
// domains.tags: syndication.sources@1 ("tag"), search.sources@1 ("tag"),
// embed.metadata@1 ("tag"), dataexport.sources@1 ("tags"), and accounts.cleanup@1 ("tags").
package contributions

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

func summarize(body string, maxRunes int) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

func workLinkPath(item content.TagWorkItem) string {
	ref := strings.TrimSpace(item.ShortCode)
	if ref == "" {
		ref = strings.TrimSpace(item.ID)
	}
	switch strings.ToLower(strings.TrimSpace(item.Kind)) {
	case "video":
		return "/videos/" + ref
	case "article":
		return "/articles/" + ref
	case "moment":
		return "/moments/" + ref
	case "visualwork":
		return "/visualworks/" + ref
	case "circle_post":
		return "/circles/posts/" + ref
	case "qa":
		return "/qa/" + ref
	case "wiki":
		return "/wiki/" + ref
	default:
		return "/works/" + strings.ToLower(strings.TrimSpace(item.Kind)) + "/" + ref
	}
}

func resolveCanonicalTag(ctx context.Context, repo api.Repository, rawID int64) (api.Tag, bool, error) {
	tag, err := repo.GetByID(ctx, rawID, nil)
	if errors.Is(err, api.ErrNotFound) {
		return api.Tag{}, false, nil
	}
	if err != nil {
		return api.Tag{}, false, err
	}
	if tag.MergedIntoTagID > 0 {
		canonIDs, err := repo.CanonicalizeIDs(ctx, []int64{rawID})
		if err != nil {
			return api.Tag{}, false, err
		}
		if len(canonIDs) > 0 && canonIDs[0] != rawID {
			canon, err := repo.GetByID(ctx, canonIDs[0], nil)
			if err == nil {
				return canon, true, nil
			}
			if !errors.Is(err, api.ErrNotFound) {
				return api.Tag{}, false, err
			}
		}
	}
	return tag, true, nil
}

// NewSyndicationSource builds the syndication.sources@1 contributor for Scope "tag".
func NewSyndicationSource(repo api.Repository, reg api.ContentRegistry) content.SyndicationSource {
	return content.SyndicationSource{
		Scope: "tag",
		Fetch: func(ctx context.Context, ref string, limit int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error) {
			if repo == nil {
				return content.SyndicationFeedMeta{}, nil, false, nil
			}
			tagID, err := strconv.ParseInt(strings.TrimSpace(ref), 10, 64)
			if err != nil || tagID <= 0 {
				return content.SyndicationFeedMeta{}, nil, false, nil
			}
			tag, found, err := resolveCanonicalTag(ctx, repo, tagID)
			if err != nil || !found {
				return content.SyndicationFeedMeta{}, nil, found, err
			}
			if limit <= 0 {
				limit = 20
			}
			if limit > 100 {
				limit = 100
			}

			summary, _ := api.ProjectLocalizedText(tag.WikiSummary, tag.DefaultLocale, nil)
			if summary == "" {
				summary = tag.DisplayName
			}
			meta := content.SyndicationFeedMeta{
				Title:       tag.DisplayName,
				Description: summarize(summary, 280),
				LinkPath:    "/tags/" + strconv.FormatInt(tag.TagID, 10),
				AuthorName:  "DokiDoki",
			}

			if reg == nil {
				return meta, []content.SyndicationItem{}, true, nil
			}
			sources := reg.ListSources()
			if len(sources) == 0 {
				return meta, []content.SyndicationItem{}, true, nil
			}

			expanded, err := repo.ExpandQueryIDs(ctx, []int64{tag.TagID}, false)
			if err != nil {
				return meta, nil, false, err
			}

			type workKey struct {
				kind string
				id   string
			}
			seen := make(map[workKey]struct{})
			merged := make([]content.TagWorkItem, 0, limit)
			var lastErr error
			succeeded := 0
			for _, src := range sources {
				if src.ListByTagIDs == nil {
					continue
				}
				rows, _, srcErr := src.ListByTagIDs(ctx, content.TagContentQuery{
					TagIDs: expanded,
					Sort:   "latest",
					Limit:  limit,
				})
				if srcErr != nil {
					lastErr = srcErr
					continue
				}
				succeeded++
				for _, item := range rows {
					if item.Kind == "" {
						item.Kind = src.Kind
					}
					if item.ID == "" {
						continue
					}
					k := workKey{kind: item.Kind, id: item.ID}
					if _, dup := seen[k]; dup {
						continue
					}
					seen[k] = struct{}{}
					merged = append(merged, item)
				}
			}
			if succeeded == 0 && lastErr != nil {
				return meta, nil, false, lastErr
			}

			slices.SortFunc(merged, func(a, b content.TagWorkItem) int {
				if c := cmp.Compare(b.PublishedAt, a.PublishedAt); c != 0 {
					return c
				}
				if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
					return c
				}
				return cmp.Compare(b.ID, a.ID)
			})
			if len(merged) > limit {
				merged = merged[:limit]
			}

			items := make([]content.SyndicationItem, 0, len(merged))
			for _, it := range merged {
				items = append(items, content.SyndicationItem{
					ID:        it.Kind + ":" + it.ID,
					Title:     it.Title,
					Summary:   summarize(it.Summary, 400),
					LinkPath:  workLinkPath(it),
					CreatedAt: it.PublishedAt,
					UpdatedAt: it.PublishedAt,
				})
			}
			return meta, items, true, nil
		},
	}
}

// NewSearchSource builds the search.sources@1 contributor for Kind "tag".
func NewSearchSource(repo api.Repository) content.SearchSource {
	return content.SearchSource{
		Kind: "tag",
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if repo == nil {
				return []content.SearchItem{}, nil
			}
			items, err := repo.SearchLocalTags(ctx, q)
			if err != nil {
				return nil, err
			}
			for i := range items {
				items[i].Kind = "tag"
			}
			return items, nil
		},
	}
}

// NewEmbedMetadataProvider builds the embed.metadata@1 provider for Kind "tag".
func NewEmbedMetadataProvider(repo api.Repository) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: "tag",
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			if repo == nil {
				return content.EmbedMetadata{}, false, nil
			}
			tagID, err := strconv.ParseInt(strings.TrimSpace(ref), 10, 64)
			if err != nil || tagID <= 0 {
				return content.EmbedMetadata{}, false, nil
			}
			tag, found, err := resolveCanonicalTag(ctx, repo, tagID)
			if err != nil || !found {
				return content.EmbedMetadata{}, false, err
			}
			summary, _ := api.ProjectLocalizedText(tag.WikiSummary, tag.DefaultLocale, nil)
			idStr := strconv.FormatInt(tag.TagID, 10)
			return content.EmbedMetadata{
				Kind:          "tag",
				ID:            idStr,
				CanonicalPath: "/tags/" + idStr,
				Title:         tag.DisplayName,
				Description:   summarize(summary, 200),
				ThumbnailURL:  tag.CoverKey,
				OEmbedType:    "link",
				PublishedAt:   tag.CreatedAt,
			}, true, nil
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor for ID "tags".
func NewExportSource(repo api.Repository) content.ExportSource {
	return content.ExportSource{
		ID:       "tags",
		Filename: "tags-subscriptions.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if repo == nil {
				return []byte(`{"subscribedTags":[]}`), nil
			}
			rows, err := repo.ExportSubscribedTags(ctx, accountID)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(rows))
			for _, row := range rows {
				var subAt string
				if row.SubscribedAt > 0 {
					subAt = time.UnixMilli(row.SubscribedAt).UTC().Format(time.RFC3339)
				}
				items = append(items, map[string]any{
					"tagId":         row.Tag.TagID,
					"defaultLocale": row.Tag.DefaultLocale,
					"displayName":   row.Tag.DisplayName,
					"subscribedAt":  subAt,
				})
			}
			return json.MarshalIndent(map[string]any{
				"subscribedTags": items,
			}, "", "  ")
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "tags".
func NewCleanupHook(repo api.Repository) content.CleanupHook {
	return content.CleanupHook{
		ID: "tags",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if repo == nil {
				return nil
			}
			return repo.CleanupAccountSubscriptions(ctx, accountID)
		},
	}
}
