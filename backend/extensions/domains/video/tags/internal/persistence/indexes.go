package persistence

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func EnsureIndexes(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		if err := indexes.EnsureUniqueFields(ctx, db.Collection("video-tags"), "tagId", "tagNameList.tagName.name"); err != nil {
			return err
		}
		_, err := db.Collection("sequence-values").UpdateOne(ctx, bson.M{"_id": "video-tag"},
			bson.M{"$setOnInsert": bson.M{"sequenceValue": 0}}, options.UpdateOne().SetUpsert(true))
		return err
	}
}
