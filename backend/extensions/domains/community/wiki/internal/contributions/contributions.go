// Package contributions implements cross-leaf passive contribution adapters for domains.wiki:
// comments.targets@1, content.embed-resolvers@1, search.sources@1, tags.content-sources@1,
// moderation.targets@1, embed.metadata@1, dataexport.sources@1, and accounts.cleanup@1.
package contributions

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
)

const wikiKind = "entry"

func summarize(raw string, maxRunes int) string {
	trimmed := strings.TrimSpace(raw)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

// NewCommentTargetResolver builds the comments.targets@1 resolver for TargetType "entry".
func NewCommentTargetResolver(st api.Store) content.TargetResolver {
	return content.TargetResolver{
		TargetType: wikiKind,
		Resolve: func(ctx context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			entryRef := strings.TrimSpace(ref)
			if entryRef == "" {
				return content.ResolvedTarget{}, false, nil
			}
			entry, err := st.GetEntryByRef(ctx, entryRef)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			accessible := entry.Status == api.StatusPublished
			reason := ""
			if !accessible {
				reason = "not_published"
			}
			return content.ResolvedTarget{
				TargetType:     wikiKind,
				TargetID:       entry.EntryID,
				OwnerAccountID: entry.CreatorAccountID,
				OwnerUID:       entry.CreatorUID,
				Accessible:     accessible,
				DenyingReason:  reason,
				Policy: content.CommentPolicy{
					Mode: "open",
				},
			}, true, nil
		},
	}
}

// NewEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "entry".
func NewEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: wikiKind,
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			out := make(map[string]content.EmbedCard, len(ids))
			if st == nil || len(ids) == 0 {
				return out, nil
			}
			entries, err := st.BatchGetEntriesByRef(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				entry, ok := entries[id]
				if !ok {
					out[id] = content.EmbedCard{
						Kind:      wikiKind,
						ID:        id,
						Available: false,
						Reason:    "not_found",
					}
					continue
				}
				if entry.Status != api.StatusPublished {
					out[id] = content.EmbedCard{
						Kind:      wikiKind,
						ID:        entry.EntryID,
						Available: false,
						Reason:    "not_published",
					}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      wikiKind,
					ID:        entry.EntryID,
					Title:     entry.Title,
					Summary:   summarize(entry.Summary, 200),
					CoverURL:  entry.CoverKey,
					AuthorUID: entry.CreatorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewSearchSource builds the search.sources@1 contributor for Kind "entry".
func NewSearchSource(st api.Store) content.SearchSource {
	return content.SearchSource{
		Kind: wikiKind,
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if st == nil {
				return []content.SearchItem{}, nil
			}
			items, err := st.SearchLocalEntries(ctx, q)
			if err != nil {
				return nil, err
			}
			for i := range items {
				items[i].Kind = wikiKind
			}
			return items, nil
		},
	}
}

// NewTagContentSource builds the tags.content-sources@1 contributor for Kind "entry".
func NewTagContentSource(st api.Store) content.TagContentSource {
	return content.TagContentSource{
		Kind: wikiKind,
		ListByTagIDs: func(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			if st == nil {
				return []content.TagWorkItem{}, false, nil
			}
			return st.ListEntriesByTagIDs(ctx, q)
		},
		CountByTags: func(ctx context.Context, tagIDs []int64) (int64, error) {
			if st == nil {
				return 0, nil
			}
			return st.CountEntriesByTagIDs(ctx, tagIDs)
		},
	}
}

// NewModerationTarget builds the moderation.targets@1 handler for TargetType "entry".
func NewModerationTarget(st api.Store) content.ModerationTarget {
	return content.ModerationTarget{
		TargetType: wikiKind,
		Snapshot: func(ctx context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			if st == nil {
				return content.ModerationSnapshot{}, false, nil
			}
			entry, err := st.GetEntryByRef(ctx, targetID)
			if errors.Is(err, api.ErrNotFound) {
				return content.ModerationSnapshot{}, false, nil
			}
			if err != nil {
				return content.ModerationSnapshot{}, false, err
			}
			mediaKeys := make([]string, 0, len(entry.ImageKeys)+1)
			if entry.CoverKey != "" {
				mediaKeys = append(mediaKeys, entry.CoverKey)
			}
			for _, key := range entry.ImageKeys {
				if key != "" && !slices.Contains(mediaKeys, key) {
					mediaKeys = append(mediaKeys, key)
				}
			}
			return content.ModerationSnapshot{
				TargetType:      wikiKind,
				TargetID:        entry.EntryID,
				AuthorAccountID: entry.CreatorAccountID,
				AuthorUID:       entry.CreatorUID,
				Title:           entry.Title,
				Body:            entry.BodyMarkdown,
				MediaKeys:       mediaKeys,
				Status:          entry.Status,
				CreatedAt:       entry.CreatedAt,
			}, true, nil
		},
		Remove: func(ctx context.Context, targetID, _, _ string) error {
			if st == nil {
				return nil
			}
			_, err := st.SetEntryStatus(ctx, targetID, api.StatusRemoved, 0)
			if errors.Is(err, api.ErrNotFound) {
				return nil
			}
			return err
		},
		Restore: func(ctx context.Context, targetID, _, _ string) error {
			if st == nil {
				return nil
			}
			_, err := st.SetEntryStatus(ctx, targetID, api.StatusPublished, 0)
			if errors.Is(err, api.ErrNotFound) {
				return nil
			}
			return err
		},
	}
}

// NewEmbedMetadataProvider builds the embed.metadata@1 provider for Kind "entry".
func NewEmbedMetadataProvider(st api.Store) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: wikiKind,
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			if st == nil {
				return content.EmbedMetadata{}, false, nil
			}
			entryRef := strings.TrimSpace(ref)
			if entryRef == "" {
				return content.EmbedMetadata{}, false, nil
			}
			entry, err := st.GetEntryByRef(ctx, entryRef)
			if errors.Is(err, api.ErrNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			if entry.Status != api.StatusPublished {
				return content.EmbedMetadata{}, false, nil
			}
			return content.EmbedMetadata{
				Kind:          wikiKind,
				ID:            entry.EntryID,
				CanonicalPath: "/wiki/" + entry.Slug,
				Title:         entry.Title,
				Description:   summarize(entry.Summary, 200),
				ThumbnailURL:  entry.CoverKey,
				OEmbedType:    "link",
				PublishedAt:   entry.CreatedAt,
			}, true, nil
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor writing wiki-export.json.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "wiki",
		Filename: "wiki-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 hook withdrawing pending proposals on account anonymization.
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "wiki",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}
