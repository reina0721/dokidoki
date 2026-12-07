package store

import (
	"context"
	"fmt"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type AssetReader struct {
	Database docconn.Connection
}

func NewAssetReader(db docconn.Connection) AssetReader {
	return AssetReader{Database: db}
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		db := docconn.Database(r.Database)
		if db == nil {
			return nil
		}
		cursor, err := db.Collection("video-comments").Find(
			ctx,
			bson.M{
				"tombstoned": bson.M{"$ne": true},
				"images.0":   bson.M{"$exists": true},
			},
			options.Find().
				SetProjection(bson.M{"commentId": 1, "images": 1}).
				SetSort(bson.D{{Key: "_id", Value: int32(1)}}).
				SetBatchSize(int32(limit)),
		)
		if err != nil {
			return err
		}
		defer cursor.Close(ctx)
		for cursor.Next(ctx) {
			var row struct {
				CommentID string   `bson:"commentId"`
				Images    []string `bson:"images"`
			}
			if err := cursor.Decode(&row); err != nil {
				return err
			}
			entity := "comment/" + row.CommentID
			for idx, key := range row.Images {
				if key == "" {
					continue
				}
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        fmt.Sprintf("image/%d", idx),
					Fingerprint: media.Fingerprint(key),
				}); err != nil {
					return err
				}
			}
		}
		return cursor.Err()
	})
}
