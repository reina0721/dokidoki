package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureLookup(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		if err := indexes.EnsureIndexes(ctx, db.Collection("video-watch-records"), true, []string{"accountId", "videoId", "watchDay"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection("browsing-histories"), true, []string{"accountId", "targetType", "targetId"}); err != nil {
			return err
		}
		if read, ok := indexes.(interface {
			EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
		}); ok {
			if err := read.EnsureReadIndex(ctx, db.Collection("browsing-histories"), "accountId", "targetType", "updatedAt"); err != nil {
				return err
			}
			if err := read.EnsureReadIndex(ctx, db.Collection("browsing-histories"), "accountId", "updatedAt", "targetId"); err != nil {
				return err
			}
		}
		if db == nil {
			return nil
		}
		if _, err := db.Collection(collectionPlaybackProgress).Indexes().CreateMany(ctx, []mongo.IndexModel{
			{
				Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "videoUuid", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "updatedAt", Value: -1}},
			},
		}); err != nil {
			return err
		}
		if _, err := db.Collection(collectionWatchLater).Indexes().CreateMany(ctx, []mongo.IndexModel{
			{
				Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "targetId", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "position", Value: 1}},
			},
			{
				Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "addedAt", Value: -1}},
			},
		}); err != nil {
			return err
		}
		_, err := db.Collection(collectionConsumptionProgress).Indexes().CreateMany(ctx, []mongo.IndexModel{
			{
				Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "targetId", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "updatedAt", Value: -1}},
			},
			{
				Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "updatedAt", Value: -1}},
			},
		})
		return err
	}
}
