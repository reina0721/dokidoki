package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func Ensure(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	for _, name := range []string{upvotes, downvotes} {
		coll := db.Collection(name)
		if err := indexes.EnsureIndexes(ctx, coll, true, []string{"videoId", "UUID"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, coll, false, []string{"UUID"}, []string{"videoId"}); err != nil {
			return err
		}
	}
	return nil
}
