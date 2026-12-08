package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

func ExportAccountFavorites(ctx context.Context, ds datastore.Store, accountID string) ([]byte, error) {
	if ds == nil {
		return nil, errors.New("favorites datastore unavailable")
	}
	var folders []folderDoc
	if err := ds.Collection(collectionFavorites).Find(ctx, datastore.Eq("ownerAccountId", accountID), datastore.FindOptions{}, &folders); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(folders))
	for _, row := range folders {
		var itemDocs []favoriteItemDoc
		if err := ds.Collection(collectionFavoriteItems).Find(ctx, datastore.Eq("favoriteId", row.FavoriteID), datastore.FindOptions{}, &itemDocs); err != nil {
			return nil, err
		}
		videoUUIDs := make([]string, 0)
		items := make([]map[string]any, 0, len(itemDocs))
		for _, it := range itemDocs {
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

	var subDocs []subscriptionDoc
	if err := ds.Collection(collectionFavoriteSubs).Find(
		ctx,
		datastore.Eq("subscriberAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&subDocs,
	); err != nil {
		return nil, err
	}
	subs := make([]map[string]any, 0, len(subDocs))
	for _, sd := range subDocs {
		subs = append(subs, map[string]any{
			"favoriteId":   sd.FavoriteID,
			"subscribedAt": sd.CreatedAt,
		})
	}

	return json.MarshalIndent(map[string]any{
		"favorites":     out,
		"subscriptions": subs,
	}, "", "  ")
}
