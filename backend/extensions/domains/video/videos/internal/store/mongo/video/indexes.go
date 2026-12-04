package persistence

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

// EnsureIndexes repairs the sequence from both live and archived videos without lowering it.
func EnsureIndexes(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	var highest int64
	for _, name := range []string{"videos", "removed-videos"} {
		videos := db.Collection(name)
		if err := indexes.EnsureUniqueFields(ctx, videos, "videoId"); err != nil {
			return err
		}
		var last struct {
			ID int64 `bson:"videoId"`
		}
		err := videos.FindOne(ctx, bson.M{}, options.FindOne().SetSort(bson.D{{Key: "videoId", Value: -1}}).SetProjection(bson.M{"videoId": 1})).Decode(&last)
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return err
		}
		if last.ID > highest {
			highest = last.ID
		}
	}
	_, err := db.Collection("sequence-values").UpdateOne(ctx, bson.M{"_id": "video"}, bson.M{"$max": bson.M{"sequenceValue": highest}}, options.UpdateOne().SetUpsert(true))
	if err != nil {
		return err
	}
	if readIndexes, ok := indexes.(interface {
		EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
	}); ok {
		// Equality alone keeps the historical record order within each status,
		// including the public homepage's limit before its date sort.
		return readIndexes.EnsureReadIndex(ctx, db.Collection("videos"), "pendingReview")
	}
	return nil
}
