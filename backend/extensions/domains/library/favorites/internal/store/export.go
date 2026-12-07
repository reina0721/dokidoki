package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func ExportAccountFavorites(ctx context.Context, conn docconn.Connection, accountID string) ([]byte, error) {
	db := docconn.Database(conn)
	cur, err := db.Collection(collectionFavorites).Find(ctx, bson.M{"ownerAccountId": accountID})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors do not invalidate already decoded export records.
		_ = cur.Close(ctx)
	}()
	out := make([]map[string]any, 0)
	for cur.Next(ctx) {
		var row folderDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		itemCur, err := db.Collection(collectionFavoriteItems).Find(ctx, bson.M{"favoriteId": row.FavoriteID})
		if err != nil {
			return nil, err
		}
		videoUUIDs := make([]string, 0)
		items := make([]map[string]any, 0)
		for itemCur.Next(ctx) {
			var it favoriteItemDoc
			if err := itemCur.Decode(&it); err != nil {
				_ = itemCur.Close(ctx) // Close nested cursor before returning decode error.
				return nil, err
			}
			it = normalizeItemDoc(it)
			if it.TargetType == api.TargetVideo {
				videoUUIDs = append(videoUUIDs, it.TargetRef)
			}
			entry := map[string]any{
				"targetType": it.TargetType,
				"targetRef":  it.TargetRef,
				"sortWeight": it.SortWeight,
				"addedAt":    it.AddedAt,
			}
			if it.Title != "" {
				entry["title"] = it.Title
			}
			if it.Note != "" {
				entry["note"] = it.Note
			}
			items = append(items, entry)
		}
		itemErr := itemCur.Err()
		_ = itemCur.Close(ctx) // Nested cursor drained; close error cannot change decoded items.
		if itemErr != nil {
			return nil, itemErr
		}
		folderEntry := map[string]any{
			"favoriteId": row.FavoriteID,
			"title":      row.Title,
			"visibility": row.Visibility,
			"createdAt":  row.CreatedAt,
			"videoUuids": videoUUIDs,
			"items":      items,
		}
		if row.Description != "" {
			folderEntry["description"] = row.Description
		}
		if row.Cover != "" {
			folderEntry["cover"] = row.Cover
		}
		out = append(out, folderEntry)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}

	subs := make([]map[string]any, 0)
	subCur, err := db.Collection(collectionFavoriteSubs).Find(
		ctx,
		bson.M{"subscriberAccountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Subscription export cursor drained or errored; close error cannot alter decoded rows.
		_ = subCur.Close(ctx)
	}()
	for subCur.Next(ctx) {
		var sd subscriptionDoc
		if err := subCur.Decode(&sd); err != nil {
			return nil, err
		}
		subs = append(subs, map[string]any{
			"favoriteId":   sd.FavoriteID,
			"subscribedAt": sd.CreatedAt,
		})
	}
	if err := subCur.Err(); err != nil {
		return nil, err
	}

	return json.MarshalIndent(map[string]any{
		"favorites":     out,
		"subscriptions": subs,
	}, "", "  ")
}
