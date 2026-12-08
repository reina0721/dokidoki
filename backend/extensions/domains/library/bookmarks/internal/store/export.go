package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// ExportAccountBookmarks serializes one account's private bookmarks and notes for dataexport.sources@1.
func ExportAccountBookmarks(ctx context.Context, ds datastore.Store, accountID string) ([]byte, error) {
	col, err := bookmarksCollection(ds)
	if err != nil {
		return nil, err
	}
	var docs []bookmarkDoc
	if err := col.Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("bookmarkId")}},
		&docs,
	); err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(docs))
	for _, d := range docs {
		tags := d.Tags
		if tags == nil {
			tags = []string{}
		}
		entry := map[string]any{
			"bookmarkId": d.BookmarkID,
			"kind":       deriveKind(d.TimeSeconds, d.ParagraphHash, d.QuoteText),
			"targetType": d.TargetType,
			"targetId":   d.TargetID,
			"tags":       tags,
			"createdAt":  d.CreatedAt,
			"updatedAt":  d.UpdatedAt,
		}
		if d.WorkTitle != "" {
			entry["workTitle"] = d.WorkTitle
		}
		if d.TimeSeconds != nil {
			entry["timeSeconds"] = *d.TimeSeconds
		}
		if d.PartID != "" {
			entry["partId"] = d.PartID
		}
		if d.ParagraphHash != "" {
			entry["paragraphHash"] = d.ParagraphHash
		}
		if d.QuoteText != "" {
			entry["quoteText"] = d.QuoteText
		}
		if d.StartOffset != nil {
			entry["startOffset"] = *d.StartOffset
		}
		if d.EndOffset != nil {
			entry["endOffset"] = *d.EndOffset
		}
		if d.Note != "" {
			entry["note"] = d.Note
		}
		if d.Color != "" {
			entry["color"] = d.Color
		}
		items = append(items, entry)
	}
	return json.MarshalIndent(map[string]any{"bookmarks": items}, "", "  ")
}

// CleanupAccountBookmarks removes all private bookmarks owned by accountID upon account anonymization (accounts.cleanup@1).
func CleanupAccountBookmarks(ctx context.Context, ds datastore.Store, accountID string) error {
	col, err := bookmarksCollection(ds)
	if err != nil {
		return err
	}
	_, err = col.DeleteMany(ctx, datastore.Eq("accountId", accountID))
	return err
}
