package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type AssetReader struct{ Database Source }

func (s AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		filter := bson.M{
			"$or": bson.A{
				bson.M{"avatar": bson.M{"$type": "string", "$ne": ""}},
				bson.M{"userBannerImage": bson.M{"$type": "string", "$ne": ""}},
			},
		}
		cursor, err := docconn.Database(s.Database).Collection("user-infos").Find(
			ctx,
			filter,
			options.Find().
				SetProjection(bson.M{"UUID": 1, "avatar": 1, "userBannerImage": 1}).
				SetSort(bson.D{{Key: "_id", Value: 1}}).
				SetBatchSize(int32(limit)),
		)
		if err != nil {
			return err
		}
		defer cursor.Close(ctx)
		for cursor.Next(ctx) {
			var row struct {
				ID     string `bson:"UUID"`
				Avatar string `bson:"avatar"`
				Banner string `bson:"userBannerImage"`
			}
			if err := cursor.Decode(&row); err != nil {
				return err
			}
			if row.Avatar != "" {
				if err := emit(media.Use{Entity: "profile/" + row.ID, Slot: "avatar", Fingerprint: media.Fingerprint(row.Avatar)}); err != nil {
					return err
				}
			}
			if row.Banner != "" {
				if err := emit(media.Use{Entity: "profile/" + row.ID, Slot: "banner", Fingerprint: media.Fingerprint(row.Banner)}); err != nil {
					return err
				}
			}
		}
		return cursor.Err()
	})
}
