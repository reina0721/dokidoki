package api

import (
	"context"
	documents "github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/bson"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/indexes"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/projections"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Adapters exposes driver helpers without opening a client.
type Adapters struct{}

// Documents opens a collection whose nested documents decode as JSON objects.
func (Adapters) Documents(db *mongo.Database, name string, opts ...options.Lister[options.CollectionOptions]) *mongo.Collection {
	return documents.Documents(db, name, opts...)
}

func (Adapters) SimpleCollation() *options.AggregateOptionsBuilder {
	return documents.SimpleCollation()
}

func (Adapters) AggregateRows(ctx context.Context, c *mongo.Collection, pipeline bson.A, opts ...options.Lister[options.AggregateOptions]) ([]map[string]any, error) {
	return documents.AggregateRows[map[string]any](ctx, c, pipeline, opts...)
}

func (Adapters) EnsureUniqueFields(ctx context.Context, c *mongo.Collection, fields ...string) error {
	return indexes.EnsureUniqueFields(ctx, c, fields...)
}

func (Adapters) EnsureIndexes(ctx context.Context, c *mongo.Collection, unique bool, keys ...[]string) error {
	return indexes.EnsureIndexes(ctx, c, unique, keys...)
}

// EnsureReadIndex only supplies a performance index. The read path can run without it.
func (Adapters) EnsureReadIndex(ctx context.Context, c *mongo.Collection, fields ...string) error {
	return indexes.EnsureReadIndex(ctx, c, fields...)
}

// EnsureReadProjection attaches a read-only, versioned field export to its source.
func (Adapters) EnsureReadProjection(ctx context.Context, db *mongo.Database, name, source string, fields ...string) error {
	return projections.Ensure(ctx, db, name, source, fields...)
}

// EnsureBooleanReadProjection restricts both rows and fields in the owner's view.
func (Adapters) EnsureBooleanReadProjection(ctx context.Context, db *mongo.Database, name, source, field string, value bool, fields ...string) error {
	return projections.EnsureBool(ctx, db, name, source, field, value, fields...)
}

// EnsureStringReadProjection restricts a versioned export to one owner-defined category.
func (Adapters) EnsureStringReadProjection(ctx context.Context, db *mongo.Database, name, source, field, value string, fields ...string) error {
	return projections.EnsureString(ctx, db, name, source, field, value, fields...)
}

func (Adapters) EnsureLegacyPayload(ctx context.Context, db *mongo.Database, name, source, key string) error {
	return projections.EnsureLegacyPayload(ctx, db, name, source, key)
}
