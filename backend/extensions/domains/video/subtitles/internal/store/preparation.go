package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	collectionSubtitles   = "video-subtitles"
	collectionSubmissions = "video-subtitle-submissions"
)

// Preparation declares MongoDB collection indexes owned exclusively by domains.subtitles.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "subtitles",
		Order:    86,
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
	subCol := db.Collection(collectionSubtitles)
	if _, err := subCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "subtitleId", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "partId", Value: 1}, {Key: "language", Value: 1}},
		},
	}); err != nil {
		return err
	}

	submCol := db.Collection(collectionSubmissions)
	_, err := submCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "submissionId", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "status", Value: 1}, {Key: "createdAt", Value: -1}},
		},
	})
	return err
}
