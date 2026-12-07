package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AssetReader scans topic cover keys owned by domains.topics for assets.uses@1.
type AssetReader struct {
	Database docconn.Connection
}

// AssetUses streams bounded pages of asset reference fingerprints for topic covers.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		cursor, err := docconn.Database(r.Database).Collection(topicsCollection).Find(
			ctx,
			bson.M{"cover": bson.M{"$exists": true, "$ne": ""}},
			options.Find().
				SetSort(bson.D{{Key: "_id", Value: 1}}).
				SetBatchSize(int32(limit)).
				SetProjection(bson.M{"topicId": 1, "cover": 1}),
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
				TopicID string `bson:"topicId"`
				Cover   string `bson:"cover"`
			}
			if err := cursor.Decode(&row); err != nil {
				return err
			}
			if row.TopicID == "" || row.Cover == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "topic/" + row.TopicID,
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.Cover),
			}); err != nil {
				return err
			}
		}
		return cursor.Err()
	})
}
