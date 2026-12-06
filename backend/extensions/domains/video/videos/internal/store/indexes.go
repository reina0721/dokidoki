package store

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

// EnsureIndexes installs unique videoUuid indexes and a Mongo partial unique index on
// positive videoId ({videoId: {$gt: 0}}) so draft videos bind only UUIDv7 videoUuid
// without colliding before publication approval (Decision D4).
func EnsureIndexes(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	var highest int64
	for _, name := range []string{"videos", "removed-videos"} {
		col := db.Collection(name)
		if err := indexes.EnsureUniqueFields(ctx, col, "videoUuid"); err != nil {
			return err
		}
		_, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys: bson.D{{Key: "videoId", Value: 1}},
			Options: options.Index().
				SetName("videoId_partial_unique").
				SetUnique(true).
				SetPartialFilterExpression(bson.M{"videoId": bson.M{"$gt": 0}}),
		})
		if err != nil {
			return err
		}
		var last struct {
			ID int64 `bson:"videoId"`
		}
		err = col.FindOne(ctx, bson.M{"videoId": bson.M{"$gt": 0}}, options.FindOne().SetSort(bson.D{{Key: "videoId", Value: -1}}).SetProjection(bson.M{"videoId": 1})).Decode(&last)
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
		videosCol := db.Collection("videos")
		for _, fields := range [][]string{
			{"pendingReview", "uploadDate", "videoId"},
			{"uploaderUUID", "pendingReview", "uploadDate", "videoId"},
			{"pendingReview", "watchedCount", "videoId"},
			{"pendingReview", "editDateTime", "videoUuid"},
			{"pendingReview", "tagIds", "uploadDate"},
		} {
			if err := readIndexes.EnsureReadIndex(ctx, videosCol, fields...); err != nil {
				return err
			}
		}
	}
	return nil
}
