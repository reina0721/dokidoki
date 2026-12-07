package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type AssetReader struct{ Database docconn.Connection }

func NewAssetReader(db docconn.Connection) AssetReader { return AssetReader{Database: db} }

func (s AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		cursor, err := docconn.Database(s.Database).Collection("feed-groups").Find(ctx, bson.M{"customCover": bson.M{"$type": "string", "$ne": ""}}, options.Find().SetProjection(bson.M{"feedGroupUuid": 1, "customCover": 1}).SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(int32(limit)))
		if err != nil {
			return err
		}
		defer cursor.Close(ctx)
		for cursor.Next(ctx) {
			var row struct {
				ID   string `bson:"feedGroupUuid"`
				Name string `bson:"customCover"`
			}
			if err := cursor.Decode(&row); err != nil {
				return err
			}
			if err := emit(media.Use{Entity: "group/" + row.ID, Slot: "cover", Fingerprint: media.Fingerprint(row.Name)}); err != nil {
				return err
			}
		}
		return cursor.Err()
	})
}
