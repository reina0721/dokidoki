package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureLookup(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		if err := indexes.EnsureIndexes(ctx, db.Collection("video-watch-records"), true, []string{"accountId", "videoId", "watchDay"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection("browsing-histories"), true, []string{"accountId", "targetType", "targetId"}); err != nil {
			return err
		}
		if read, ok := indexes.(interface {
			EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
		}); ok {
			if err := read.EnsureReadIndex(ctx, db.Collection("browsing-histories"), "accountId", "targetType", "updatedAt"); err != nil {
				return err
			}
			return read.EnsureReadIndex(ctx, db.Collection("browsing-histories"), "accountId", "updatedAt", "targetId")
		}
		return nil
	}
}
