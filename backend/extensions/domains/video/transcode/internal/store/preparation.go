package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	collectionJobs       = "video-transcode-jobs"
	collectionRenditions = "video-renditions"
)

// Preparation declares MongoDB collection indexes owned exclusively by domains.transcode.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "transcode",
		Order:    85,
		Suborder: 0,
		Ensure: func(ctx context.Context, conn docconn.Connection) error {
			db := docconn.Database(conn)
			if db == nil {
				return nil
			}
			return EnsureIndexes(ctx, db)
		},
	}
}

func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	jobsCol := db.Collection(collectionJobs)
	if _, err := jobsCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "jobId", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "partId", Value: 1}, {Key: "createdAt", Value: -1}},
		},
	}); err != nil {
		return err
	}

	rendCol := db.Collection(collectionRenditions)
	_, err := rendCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "videoUuid", Value: 1}, {Key: "partId", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	return err
}
