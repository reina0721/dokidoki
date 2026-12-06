package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func EnsureIndex(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		folders := db.Collection(collectionFavorites)
		if err := indexes.EnsureUniqueFields(ctx, folders, "favoritesId"); err != nil {
			return err
		}
		if comp, ok := indexes.(interface {
			EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
		}); ok {
			items := db.Collection(collectionFavoriteItems)
			if err := comp.EnsureIndexes(ctx, items, true, []string{"favoriteId", "videoUuid"}); err != nil {
				return err
			}
			if err := comp.EnsureIndexes(ctx, items, false, []string{"favoriteId", "addedAt", "videoUuid"}); err != nil {
				return err
			}
			if err := comp.EnsureIndexes(ctx, items, false, []string{"favoriteId", "sortWeight", "addedAt"}); err != nil {
				return err
			}
			subs := db.Collection(collectionFavoriteSubs)
			if err := comp.EnsureIndexes(ctx, subs, true, []string{"favoriteId", "subscriberAccountId"}); err != nil {
				return err
			}
			collabs := db.Collection(collectionFavoriteCollabs)
			if err := comp.EnsureIndexes(ctx, collabs, true, []string{"favoriteId", "collaboratorAccountId"}); err != nil {
				return err
			}
		}
		if readIndexes, ok := indexes.(interface {
			EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
		}); ok {
			if err := readIndexes.EnsureReadIndex(ctx, folders, "creator"); err != nil {
				return err
			}
			if err := readIndexes.EnsureReadIndex(ctx, folders, "ownerAccountId", "createdAt"); err != nil {
				return err
			}
			if err := readIndexes.EnsureReadIndex(ctx, folders, "ownerAccountId", "updatedAt", "favoritesId"); err != nil {
				return err
			}
		}
		if db == nil {
			return nil
		}
		// Partial unique index on polymorphic (favoriteId, targetType, targetRef) avoids colliding with legacy docs lacking targetType.
		if _, err := db.Collection(collectionFavoriteItems).Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys: bson.D{
				{Key: "favoriteId", Value: 1},
				{Key: "targetType", Value: 1},
				{Key: "targetRef", Value: 1},
			},
			Options: options.Index().
				SetUnique(true).
				SetPartialFilterExpression(bson.M{"targetType": bson.M{"$exists": true, "$gt": ""}}),
		}); err != nil {
			return err
		}
		if _, err := db.Collection(collectionFavoriteSubs).Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys: bson.D{{Key: "subscriberAccountId", Value: 1}, {Key: "createdAt", Value: -1}},
		}); err != nil {
			return err
		}
		if _, err := db.Collection(collectionFavoriteCollabs).Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys: bson.D{{Key: "collaboratorAccountId", Value: 1}, {Key: "createdAt", Value: -1}},
		}); err != nil {
			return err
		}
		_, err := db.Collection(collectionFavoriteCollabLogs).Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys: bson.D{{Key: "favoriteId", Value: 1}, {Key: "createdAt", Value: -1}},
		})
		return err
	}
}
