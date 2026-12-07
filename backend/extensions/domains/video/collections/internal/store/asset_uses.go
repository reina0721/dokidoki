package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type AssetReader struct {
	Database docconn.Connection
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		cur, err := docconn.Database(r.Database).Collection("video-collections").Find(
			ctx,
			bson.M{"cover": bson.M{"$nin": bson.A{"", nil}}},
			options.Find().
				SetSort(bson.D{{Key: "_id", Value: 1}}).
				SetProjection(bson.M{"_id": 0, "collectionId": 1, "cover": 1}).
				SetBatchSize(int32(limit)),
		)
		if err != nil {
			return err
		}
		defer cur.Close(ctx)
		for cur.Next(ctx) {
			var row struct {
				CollectionID string `bson:"collectionId"`
				Cover        string `bson:"cover"`
			}
			if err := cur.Decode(&row); err != nil {
				return err
			}
			if row.CollectionID == "" || row.Cover == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "collection/" + row.CollectionID,
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.Cover),
			}); err != nil {
				return err
			}
		}
		return cur.Err()
	})
}
