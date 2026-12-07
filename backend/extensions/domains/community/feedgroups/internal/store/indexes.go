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
		col := db.Collection("feed-groups")
		if err := indexes.EnsureIndexes(ctx, col, true, []string{"feedGroupUuid"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, col, false,
			[]string{"feedGroupCreatorUuid", "createDateTime", "feedGroupUuid"},
			[]string{"feedGroupCreatorUuid", "uuidList"},
			[]string{"isUpdatedAfterReview", "createDateTime", "feedGroupUuid"},
		)
	}
}

func Preparation() docconn.Preparation {
	return docconn.Preparation{ID: "feedgroups", Order: 130, Suborder: 0, Ensure: func(ctx context.Context, connection docconn.Connection) error {
		return EnsureIndex(docconn.Adapters{})(ctx, docconn.Database(connection))
	}}
}
