package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureIndex(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		col := db.Collection("danmakus")
		if err := indexes.EnsureIndexes(ctx, col, true, []string{"danmakuId"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, col, false, []string{"videoUuid", "timeSeconds", "createdAt"}); err != nil {
			return err
		}
		removed := db.Collection("removed-danmakus")
		if err := indexes.EnsureIndexes(ctx, removed, true, []string{"danmakuId"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, removed, false, []string{"videoUuid", "removedAt"})
	}
}

func Preparation() dbconn.Preparation {
	return dbconn.Preparation{ID: "danmaku", Order: 140, Suborder: 0, Ensure: func(ctx context.Context, connection dbconn.Connection) error {
		return EnsureIndex(dbconn.Adapters{})(ctx, dbconn.Database(connection))
	}}
}
