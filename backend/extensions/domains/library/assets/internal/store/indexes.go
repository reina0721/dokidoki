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
		if err := indexes.EnsureIndexes(ctx, db.Collection(reservations), false, []string{"status", "createdAt"}, []string{"expiresAt"}, []string{"owner", "purpose"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection(references), false, []string{"owner", "purpose"}, []string{"entityStage"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection(assetMetadataCol), true, []string{"assetKey"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection(assetMetadataCol), false, []string{"owner", "purpose"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection(multipartSessionsCol), true, []string{"uploadId"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection(multipartSessionsCol), false, []string{"owner", "status"}, []string{"expiresAt"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection(orphanCandidatesCol), true, []string{"objectKey"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection(orphanCandidatesCol), false, []string{"round", "firstSeenAt"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, db.Collection(orphanGCLedgerCol), false, []string{"objectKey", "recordedAt"}, []string{"recordedAt"})
	}
}

func Preparation() docconn.Preparation {
	return docconn.Preparation{ID: "assets", Order: 110, Suborder: 0, Ensure: func(ctx context.Context, connection docconn.Connection) error {
		db := docconn.Database(connection)
		return EnsureIndex(docconn.Adapters{})(ctx, db)
	}}
}
