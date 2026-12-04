package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureVoteIndexes(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		col := db.Collection("video-votes")
		if err := indexes.EnsureIndexes(ctx, col, true, []string{"videoUuid", "accountId"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, col, false, []string{"videoUuid", "direction"})
	}
}
