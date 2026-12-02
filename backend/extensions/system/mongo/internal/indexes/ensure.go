package indexes

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// EnsureUniqueFields accepts full unique indexes under any name and reports conflicting definitions.
func EnsureUniqueFields(ctx context.Context, c *mongo.Collection, fields ...string) error {
	indexes := make([][]string, len(fields))
	for i, field := range fields {
		indexes[i] = []string{field}
	}
	return EnsureIndexes(ctx, c, true, indexes...)
}

func EnsureIndexes(ctx context.Context, c *mongo.Collection, unique bool, indexes ...[]string) error {
	var existing []struct {
		Name      string   `bson:"name"`
		Key       bson.D   `bson:"key"`
		Unique    bool     `bson:"unique"`
		Sparse    bool     `bson:"sparse"`
		Partial   bson.Raw `bson:"partialFilterExpression"`
		Collation struct {
			Locale string `bson:"locale"`
		} `bson:"collation"`
	}
	cursor, err := c.Indexes().List(ctx)
	if err != nil {
		var cmd mongo.CommandError
		if !errors.As(err, &cmd) || cmd.Code != 26 {
			return fmt.Errorf("list %s indexes: %w", c.Name(), err)
		}
	} else if err = cursor.All(ctx, &existing); err != nil {
		return fmt.Errorf("read %s indexes: %w", c.Name(), err)
	}
	for _, fields := range indexes {
		found, conflicting := false, ""
		for _, idx := range existing {
			if !slices.EqualFunc(idx.Key, fields, func(key bson.E, name string) bool { return key.Key == name }) {
				continue
			}
			if !unique || (idx.Unique && !idx.Sparse && len(idx.Partial) == 0 && (idx.Collation.Locale == "" || idx.Collation.Locale == "simple")) {
				found = true
				break
			}
			conflicting = idx.Name
		}
		if found {
			continue
		}
		if conflicting != "" {
			return fmt.Errorf("%s %v requires a full unique index; existing index %s has incompatible options", c.Name(), fields, conflicting)
		}
		keys := make(bson.D, len(fields))
		for i, field := range fields {
			keys[i] = bson.E{Key: field, Value: 1}
		}
		index := mongo.IndexModel{Keys: keys}
		if unique {
			index.Options = options.Index().SetUnique(true)
		}
		_, err := c.Indexes().CreateOne(ctx, index)
		if unique && mongo.IsDuplicateKeyError(err) {
			return fmt.Errorf("%s %v contains duplicate indexed values", c.Name(), fields)
		}
		if err != nil {
			return fmt.Errorf("create index on %s %v: %w", c.Name(), fields, err)
		}
	}
	return nil
}
