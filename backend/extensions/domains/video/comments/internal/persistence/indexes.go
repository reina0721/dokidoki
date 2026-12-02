package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func Ensure(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	for _, name := range []string{"video-comments", "removed-video-comments"} {
		if err := indexes.EnsureUniqueFields(ctx, db.Collection(name), "commentRoute"); err != nil {
			return err
		}
	}
	return nil
}
