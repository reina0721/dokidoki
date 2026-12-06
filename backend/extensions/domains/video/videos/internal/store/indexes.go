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

// EnsureIndexes installs unique videoUuid indexes, a Mongo partial unique index on
// positive videoId ({videoId: {$gt: 0}}), read indexes for feeds/scheduling/stories/collaborators,
// and the unique (videoUuid, partId) index on video-heatmaps.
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
	// Unique (videoUuid, partId) index for audience replay/seek heatmaps.
	if _, err := db.Collection("video-heatmaps").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "videoUuid", Value: 1}, {Key: "partId", Value: 1}},
		Options: options.Index().SetName("videoUuid_partId_unique").SetUnique(true),
	}); err != nil {
		return err
	}
	// Compound index serving partition & subPartition filtering on GET /api/v1/videos.
	if _, err := db.Collection("videos").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "status", Value: 1},
			{Key: "visibility", Value: 1},
			{Key: "partition", Value: 1},
			{Key: "subPartition", Value: 1},
			{Key: "uploadDate", Value: -1},
		},
		Options: options.Index().SetName("videos_status_visibility_partition_sub_upload"),
	}); err != nil {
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
			{"status", "scheduledPublishAt"},
			{"format", "expiresAt"},
			{"format", "status", "visibility", "uploadDate", "videoId"},
			{"acceptedParticipantUids", "status", "uploadDate", "videoId"},
			{"acceptedParticipantAccountIds", "status", "uploadDate", "videoId"},
			{"collaborators.accountId", "editDateTime"},
		} {
			if err := readIndexes.EnsureReadIndex(ctx, videosCol, fields...); err != nil {
				return err
			}
		}
	}
	return nil
}
