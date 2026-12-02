package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureBlockIndexes(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	return indexes.EnsureIndexes(ctx, db.Collection("blocklists"), false, []string{"createDateTime"}, []string{"operatorUUID", "type", "value"})
}
