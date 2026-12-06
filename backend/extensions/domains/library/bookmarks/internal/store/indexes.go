package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	_, err := db.Collection(collectionBookmarks).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "bookmarkId", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}},
		},
		{
			Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "targetId", Value: 1}},
		},
		{
			Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "tags", Value: 1}},
		},
	})
	return err
}
