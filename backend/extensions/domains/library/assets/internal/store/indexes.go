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
		if err := indexes.EnsureIndexes(ctx, db.Collection(reservations), false, []string{"status", "createdAt"}, []string{"expiresAt"}, []string{"owner", "purpose"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, db.Collection(references), false, []string{"owner", "purpose"}, []string{"entityStage"})
	}
}

func Preparation() dbconn.Preparation {
	return dbconn.Preparation{ID: "assets", Order: 110, Suborder: 0, Ensure: func(ctx context.Context, connection dbconn.Connection) error {
		db := dbconn.Database(connection)
		return EnsureIndex(dbconn.Adapters{})(ctx, db)
	}}
}
