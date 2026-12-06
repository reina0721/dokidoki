package store

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

type existingIndex struct {
	Name    string   `bson:"name"`
	Key     bson.D   `bson:"key"`
	Unique  bool     `bson:"unique"`
	Partial bson.Raw `bson:"partialFilterExpression"`
}

func listExistingIndexes(ctx context.Context, col *mongo.Collection) ([]existingIndex, error) {
	cur, err := col.Indexes().List(ctx)
	if err != nil {
		var cmd mongo.CommandError
		if errors.As(err, &cmd) && cmd.Code == 26 {
			return nil, nil
		}
		return nil, fmt.Errorf("list %s indexes: %w", col.Name(), err)
	}
	defer cur.Close(ctx)
	var out []existingIndex
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("read %s indexes: %w", col.Name(), err)
	}
	return out, nil
}

func indexDirection(v any) int32 {
	switch n := v.(type) {
	case int32:
		return n
	case int64:
		return int32(n)
	case int:
		return int32(n)
	case float64:
		return int32(n)
	default:
		return 0
	}
}

func keysEqual(a, b bson.D) bool {
	return slices.EqualFunc(a, b, func(x, y bson.E) bool {
		return x.Key == y.Key && indexDirection(x.Value) == indexDirection(y.Value)
	})
}

func ensurePartialUniqueIndex(ctx context.Context, col *mongo.Collection, existing []existingIndex, keys bson.D, partial bson.M) error {
	for _, idx := range existing {
		if !keysEqual(idx.Key, keys) {
			continue
		}
		if idx.Unique && len(idx.Partial) > 0 {
			return nil
		}
		// Upgrade legacy full unique or non-unique floor index to partial unique
		// so child replies (floor omitted) and non-video targets never hit E11000.
		if err := col.Indexes().DropOne(ctx, idx.Name); err != nil {
			return fmt.Errorf("drop legacy index %s on %s: %w", idx.Name, col.Name(), err)
		}
		break
	}
	_, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    keys,
		Options: options.Index().SetUnique(true).SetPartialFilterExpression(partial),
	})
	if err != nil {
		return fmt.Errorf("create partial unique index on %s: %w", col.Name(), err)
	}
	return nil
}

func ensureDirectionalIndexes(ctx context.Context, col *mongo.Collection, existing []existingIndex, specs []bson.D) error {
	for _, keys := range specs {
		found := false
		for _, idx := range existing {
			if keysEqual(idx.Key, keys) && len(idx.Partial) == 0 {
				found = true
				break
			}
		}
		if found {
			continue
		}
		if _, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: keys}); err != nil {
			return fmt.Errorf("create compound index on %s: %w", col.Name(), err)
		}
	}
	return nil
}

func EnsureCommentIndexes(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		comments := db.Collection("video-comments")
		if err := indexes.EnsureIndexes(ctx, comments, true, []string{"commentId"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, comments, false, []string{"videoUuid", "createdAt"}); err != nil {
			return err
		}
		existing, err := listExistingIndexes(ctx, comments)
		if err != nil {
			return err
		}
		// Partial unique (videoUuid, floor) preserves legacy video floor uniqueness while
		// allowing child replies (floor omitted) and non-video polymorphic comments.
		if err := ensurePartialUniqueIndex(
			ctx,
			comments,
			existing,
			bson.D{{Key: "videoUuid", Value: int32(1)}, {Key: "floor", Value: int32(1)}},
			bson.M{"videoUuid": bson.M{"$type": "string"}, "floor": bson.M{"$gt": int64(0)}},
		); err != nil {
			return err
		}
		if err := ensurePartialUniqueIndex(
			ctx,
			comments,
			existing,
			bson.D{{Key: "targetType", Value: int32(1)}, {Key: "targetId", Value: int32(1)}, {Key: "floor", Value: int32(1)}},
			bson.M{"targetType": bson.M{"$type": "string"}, "targetId": bson.M{"$type": "string"}, "floor": bson.M{"$gt": int64(0)}},
		); err != nil {
			return err
		}
		if err := ensureDirectionalIndexes(ctx, comments, existing, []bson.D{
			{
				{Key: "targetType", Value: int32(1)},
				{Key: "targetId", Value: int32(1)},
				{Key: "rootCommentId", Value: int32(1)},
				{Key: "pinned", Value: int32(-1)},
				{Key: "hotScore", Value: int32(-1)},
				{Key: "commentId", Value: int32(-1)},
			},
			{
				{Key: "targetType", Value: int32(1)},
				{Key: "targetId", Value: int32(1)},
				{Key: "rootCommentId", Value: int32(1)},
				{Key: "createdAt", Value: int32(-1)},
				{Key: "commentId", Value: int32(-1)},
			},
			{
				{Key: "rootCommentId", Value: int32(1)},
				{Key: "createdAt", Value: int32(1)},
				{Key: "commentId", Value: int32(1)},
			},
			{
				{Key: "targetType", Value: int32(1)},
				{Key: "targetId", Value: int32(1)},
				{Key: "isTargetAuthor", Value: int32(1)},
				{Key: "rootCommentId", Value: int32(1)},
				{Key: "createdAt", Value: int32(-1)},
			},
			{
				{Key: "targetType", Value: int32(1)},
				{Key: "targetId", Value: int32(1)},
				{Key: "paragraphHash", Value: int32(1)},
				{Key: "rootCommentId", Value: int32(1)},
				{Key: "createdAt", Value: int32(-1)},
			},
			{
				{Key: "targetType", Value: int32(1)},
				{Key: "targetId", Value: int32(1)},
				{Key: "moderationStatus", Value: int32(1)},
				{Key: "createdAt", Value: int32(-1)},
			},
			{
				{Key: "accountId", Value: int32(1)},
				{Key: "createdAt", Value: int32(-1)},
			},
		}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection("removed-video-comments"), true, []string{"commentId"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection("video-comment-votes"), true, []string{"commentId", "accountId"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, db.Collection("video-comment-votes"), false, []string{"commentId", "direction"})
	}
}
