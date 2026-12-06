package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type exportedFavorite struct {
	FavoriteID  int64    `json:"favoriteId"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Visibility  string   `json:"visibility"`
	CreatedAt   int64    `json:"createdAt"`
	VideoUUIDs  []string `json:"videoUuids"`
}

func ExportAccountFavorites(ctx context.Context, conn dbconn.Connection, accountID string) ([]byte, error) {
	db := dbconn.Database(conn)
	cur, err := db.Collection("favorites").Find(ctx, bson.M{"ownerAccountId": accountID})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors do not invalidate already decoded export records.
		_ = cur.Close(ctx)
	}()
	var out []exportedFavorite
	for cur.Next(ctx) {
		var row struct {
			FavoriteID  int64  `bson:"favoritesId"`
			Title       string `bson:"title"`
			Description string `bson:"description"`
			Visibility  string `bson:"visibility"`
			CreatedAt   int64  `bson:"createdAt"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		itemCur, err := db.Collection("favorite-items").Find(ctx, bson.M{"favoriteId": row.FavoriteID})
		if err != nil {
			return nil, err
		}
		var videoUUIDs []string
		for itemCur.Next(ctx) {
			var it struct {
				VideoUUID string `bson:"videoUuid"`
			}
			if err := itemCur.Decode(&it); err != nil {
				_ = itemCur.Close(ctx) // Close nested cursor before returning decode error.
				return nil, err
			}
			videoUUIDs = append(videoUUIDs, it.VideoUUID)
		}
		itemErr := itemCur.Err()
		_ = itemCur.Close(ctx) // Nested cursor drained; close error cannot change decoded items.
		if itemErr != nil {
			return nil, itemErr
		}
		if videoUUIDs == nil {
			videoUUIDs = []string{}
		}
		out = append(out, exportedFavorite{
			FavoriteID:  row.FavoriteID,
			Title:       row.Title,
			Description: row.Description,
			Visibility:  row.Visibility,
			CreatedAt:   row.CreatedAt,
			VideoUUIDs:  videoUUIDs,
		})
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []exportedFavorite{}
	}
	return json.MarshalIndent(map[string]any{"favorites": out}, "", "  ")
}
