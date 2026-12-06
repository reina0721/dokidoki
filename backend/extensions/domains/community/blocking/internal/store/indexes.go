package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureBlockIndexes(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	coll := db.Collection("blocklists")
	if err := indexes.EnsureIndexes(ctx, coll, true, []string{"ruleId"}, []string{"operatorUUID", "type", "value"}); err != nil {
		return err
	}
	if err := indexes.EnsureIndexes(ctx, coll, false, []string{"createDateTime"}, []string{"operatorUid", "value", "type"}); err != nil {
		return err
	}
	if read, ok := indexes.(interface {
		EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
	}); ok {
		return read.EnsureReadIndex(ctx, coll, "operatorUUID", "type", "createDateTime")
	}
	return nil
}
