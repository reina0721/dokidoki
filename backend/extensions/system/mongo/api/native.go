package api

import (
	"context"

	documents "github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/bson"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/indexes"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/session"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Documents opens a collection whose nested documents decode as JSON objects.
func Documents(db *mongo.Database, name string, opts ...options.Lister[options.CollectionOptions]) *mongo.Collection {
	return documents.Documents(db, name, opts...)
}

func SimpleCollation() *options.AggregateOptionsBuilder { return documents.SimpleCollation() }

func AggregateRows[T ~map[string]any](ctx context.Context, c *mongo.Collection, pipeline bson.A, opts ...options.Lister[options.AggregateOptions]) ([]T, error) {
	return documents.AggregateRows[T](ctx, c, pipeline, opts...)
}

func EnsureUniqueFields(ctx context.Context, c *mongo.Collection, fields ...string) error {
	return indexes.EnsureUniqueFields(ctx, c, fields...)
}

func EnsureIndexes(ctx context.Context, c *mongo.Collection, unique bool, keys ...[]string) error {
	return indexes.EnsureIndexes(ctx, c, unique, keys...)
}

// Within is available to native repositories that already hold the selected database.
func Within(ctx context.Context, db *mongo.Database, fn func(context.Context) error) error {
	return session.Within(ctx, db, fn)
}
