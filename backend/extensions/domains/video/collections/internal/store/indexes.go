package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func EnsureIndexes(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	col := db.Collection("video-collections")
	if err := indexes.EnsureUniqueFields(ctx, col, "collectionId"); err != nil {
		return err
	}
	subCol := db.Collection("video-collection-subscriptions")
	if _, err := subCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "collectionId", Value: 1}, {Key: "accountId", Value: 1}},
		Options: options.Index().SetName("collectionId_accountId_unique").SetUnique(true),
	}); err != nil {
		return err
	}
	if readIndexes, ok := indexes.(interface {
		EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
	}); ok {
		for _, fields := range [][]string{
			{"ownerAccountId", "updatedAt"},
			{"ownerUid", "visibility", "updatedAt"},
		} {
			if err := readIndexes.EnsureReadIndex(ctx, col, fields...); err != nil {
				return err
			}
		}
		if err := readIndexes.EnsureReadIndex(ctx, subCol, "accountId", "subscribedAt"); err != nil {
			return err
		}
	}
	return nil
}

func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "video-collections",
		Order:    53,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection), docconn.Adapters{})
		},
	}
}
