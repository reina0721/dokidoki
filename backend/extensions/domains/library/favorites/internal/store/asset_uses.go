package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReader scans favorite folder cover keys for the multi-provider assets.uses@1 slot.
type AssetReader struct {
	Database docconn.Connection
}

// AssetUses streams bounded pages of favorite cover fingerprints to protect them from orphan GC.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		db := docconn.Database(r.Database)
		if db == nil {
			return nil
		}
		cursor, err := db.Collection(collectionFavorites).Find(
			ctx,
			bson.M{"cover": bson.M{"$ne": ""}},
			options.Find().
				SetSort(bson.D{{Key: "_id", Value: 1}}).
				SetBatchSize(int32(limit)).
				SetProjection(bson.M{"favoritesId": 1, "cover": 1}),
		)
		if err != nil {
			return err
		}
		defer func() {
			// Cursor close errors on read completion do not invalidate already emitted inventory entries.
			_ = cursor.Close(ctx)
		}()

		for cursor.Next(ctx) {
			var row struct {
				FavoriteID int64  `bson:"favoritesId"`
				Cover      string `bson:"cover"`
			}
			if err := cursor.Decode(&row); err != nil {
				return err
			}
			if row.FavoriteID <= 0 || row.Cover == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "favorite/" + strconv.FormatInt(row.FavoriteID, 10),
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.Cover),
			}); err != nil {
				return err
			}
		}
		return cursor.Err()
	})
}
