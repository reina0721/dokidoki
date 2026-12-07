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
		col := db.Collection("followings")
		if err := indexes.EnsureIndexes(ctx, col, true, []string{"followerUuid", "followingUuid"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, col, false,
			[]string{"followerUuid", "followingCreateTime", "_id"},
			[]string{"followingUuid", "followingCreateTime", "_id"},
			[]string{"followingUuid", "relationType", "followerUuid"},
			[]string{"followerUuid", "relationType", "followingCreateTime", "_id"},
		); err != nil {
			return err
		}
		aliases := db.Collection("relationship-aliases")
		if err := indexes.EnsureIndexes(ctx, aliases, true, []string{"ownerAccountId", "targetAccountId"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, aliases, false,
			[]string{"ownerAccountId", "updatedAt", "_id"},
		)
	}
}

func Preparation() docconn.Preparation {
	return docconn.Preparation{ID: "relationships", Order: 120, Suborder: 0, Ensure: func(ctx context.Context, connection docconn.Connection) error {
		return EnsureIndex(docconn.Adapters{})(ctx, docconn.Database(connection))
	}}
}
