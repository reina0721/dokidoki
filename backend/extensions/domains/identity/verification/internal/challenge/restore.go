package challenge

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func restoreGeneration(col *mongo.Collection, match bson.M, raw bson.Raw) func(context.Context) error {
	return func(repair context.Context) error {
		if raw == nil {
			_, err := col.DeleteOne(repair, match)
			return err
		}
		_, err := col.ReplaceOne(repair, match, raw)
		return err
	}
}
