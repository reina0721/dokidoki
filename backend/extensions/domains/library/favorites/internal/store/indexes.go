package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func EnsureIndex(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		folders := db.Collection("favorites")
		if err := indexes.EnsureUniqueFields(ctx, folders, "favoritesId"); err != nil {
			return err
		}
		if readIndexes, ok := indexes.(interface {
			EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
		}); ok {
			return readIndexes.EnsureReadIndex(ctx, folders, "creator")
		}
		return nil
	}
}
