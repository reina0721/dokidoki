package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ExportAccountBookmarks serializes one account's private bookmarks and notes for dataexport.sources@1.
func ExportAccountBookmarks(ctx context.Context, conn docconn.Connection, accountID string) ([]byte, error) {
	db, err := database(conn)
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(collectionBookmarks).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "bookmarkId", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Bookmark export cursor drained or errored; close error cannot alter decoded rows.
	}()
	items := make([]map[string]any, 0)
	for cur.Next(ctx) {
		var d bookmarkDoc
		if err := cur.Decode(&d); err != nil {
			return nil, err
		}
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
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return json.MarshalIndent(map[string]any{"bookmarks": items}, "", "  ")
}

// CleanupAccountBookmarks removes all private bookmarks owned by accountID upon account anonymization (accounts.cleanup@1).
func CleanupAccountBookmarks(ctx context.Context, conn docconn.Connection, accountID string) error {
	db, err := database(conn)
	if err != nil {
		return err
	}
	_, err = db.Collection(collectionBookmarks).DeleteMany(ctx, bson.M{"accountId": accountID})
	return err
}
