// Package projections installs versioned, field-limited read exports owned by
// their source. Consumers cannot supply a query pipeline.
package projections

import (
	"bytes"
	"context"
	"errors"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Ensure verifies the existing definition even after a simultaneous creation.
// A collection or a broader view at the expected name is a startup failure.
func Ensure(ctx context.Context, db *mongo.Database, name, source string, fields ...string) error {
	return install(ctx, db, name, source, nil, fields)
}

// EnsureBool exposes a field projection of rows matching a fixed boolean fact.
func EnsureBool(ctx context.Context, db *mongo.Database, name, source, field string, value bool, fields ...string) error {
	return ensureEqual(ctx, db, name, source, field, value, fields)
}

func EnsureString(ctx context.Context, db *mongo.Database, name, source, field, value string, fields ...string) error {
	return ensureEqual(ctx, db, name, source, field, value, fields)
}

func ensureEqual(ctx context.Context, db *mongo.Database, name, source, field string, value any, fields []string) error {
	if field == "" || strings.ContainsAny(field, ".$\x00") {
		return errors.New("invalid read projection predicate")
	}
	return install(ctx, db, name, source, mongo.Pipeline{{{Key: "$match", Value: bson.D{{Key: field, Value: value}}}}}, fields)
}
func install(ctx context.Context, db *mongo.Database, name, source string, prefix mongo.Pipeline, fields []string) error {
	if db == nil || name == "" || source == "" || name == source || len(fields) == 0 {
		return errors.New("invalid read projection")
	}
	seen := map[string]bool{}
	project := bson.D{}
	for _, f := range fields {
		if f == "" || strings.ContainsAny(f, ".$\x00") || seen[f] {
			return errors.New("invalid read projection field")
		}
		seen[f] = true
		project = append(project, bson.E{Key: f, Value: 1})
	}
	if !seen["_id"] {
		project = append(project, bson.E{Key: "_id", Value: 0})
	}
	pipeline := append(prefix, bson.D{{Key: "$project", Value: project}})
	return verifyOrCreate(ctx, db, name, source, pipeline)
}

func verifyOrCreate(ctx context.Context, db *mongo.Database, name, source string, pipeline mongo.Pipeline) error {
	lookup := func() (bool, error) {
		list, err := db.ListCollectionSpecifications(ctx, bson.D{{Key: "name", Value: name}})
		if err != nil || len(list) == 0 {
			return false, err
		}
		if len(list) != 1 || list[0].Type != "view" {
			return true, errors.New("read projection name already in use")
		}
		var cfg struct {
			ViewOn    string         `bson:"viewOn"`
			Pipeline  mongo.Pipeline `bson:"pipeline"`
			Collation bson.M         `bson:"collation"`
		}
		if err := bson.Unmarshal(list[0].Options, &cfg); err != nil {
			return true, err
		}
		if cfg.ViewOn != source || (len(cfg.Collation) > 0 && !(len(cfg.Collation) == 1 && cfg.Collation["locale"] == "simple")) {
			return true, errors.New("read projection has different source or collation")
		}
		want, err := bson.Marshal(bson.M{"pipeline": pipeline})
		if err != nil {
			return true, err
		}
		got, err := bson.Marshal(bson.M{"pipeline": cfg.Pipeline})
		if err != nil {
			return true, err
		}
		if !bytes.Equal(want, got) {
			return true, errors.New("read projection fields do not match")
		}
		return true, nil
	}
	exists, err := lookup()
	if err != nil || exists {
		return err
	}
	err = db.CreateView(ctx, name, source, pipeline)
	if err != nil {
		var command mongo.CommandError
		if !errors.As(err, &command) || command.Code != 48 {
			return err
		}
	}
	exists, err = lookup()
	if err == nil && !exists {
		return errors.New("read projection disappeared")
	}
	return err
}

// EnsureLegacyPayload exposes an established whole-document response under a
// single payload column. Its only sibling is the key used for the owner join.
func EnsureLegacyPayload(ctx context.Context, db *mongo.Database, name, source, key string) error {
	if db == nil || name == "" || source == "" || name == source || key == "" || key == "_id" || key == "payload" || strings.ContainsAny(key, ".$\x00") {
		return errors.New("invalid legacy payload projection")
	}
	project := bson.D{{Key: "_id", Value: 0}, {Key: key, Value: 1}, {Key: "payload", Value: "$$ROOT"}}
	return verifyOrCreate(ctx, db, name, source, mongo.Pipeline{{{Key: "$project", Value: project}}})
}
