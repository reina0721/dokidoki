package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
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
		if err := indexes.EnsureIndexes(ctx, col, false,
			[]string{"videoUuid", "timeSeconds", "createdAt"},
			[]string{"videoUuid", "partId", "timeSeconds", "createdAt"},
			[]string{"videoUuid", "partId", "dayKey", "timeSeconds"},
			[]string{"videoUuid", "partId", "pool", "timeSeconds"},
			[]string{"videoUuid", "partId", "pool", "accountId"},
		); err != nil {
			return err
		}

		removed := db.Collection("removed-danmakus")
		if err := indexes.EnsureIndexes(ctx, removed, true, []string{"danmakuId"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, removed, false, []string{"videoUuid", "removedAt"}); err != nil {
			return err
		}

		upvotes := db.Collection("danmaku-upvotes")
		if err := indexes.EnsureIndexes(ctx, upvotes, true, []string{"danmakuId", "accountId"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, upvotes, false, []string{"accountId", "createdAt"}); err != nil {
			return err
		}

		masks := db.Collection("danmaku-mask-segments")
		if err := indexes.EnsureIndexes(ctx, masks, true, []string{"videoUuid", "partId", "segmentIndex"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, masks, false, []string{"videoUuid", "partId", "startMs", "endMs"})
	}
}

func Preparation() docconn.Preparation {
	return docconn.Preparation{ID: "danmaku", Order: 140, Suborder: 0, Ensure: func(ctx context.Context, connection docconn.Connection) error {
		return EnsureIndex(docconn.Adapters{})(ctx, docconn.Database(connection))
	}}
}
