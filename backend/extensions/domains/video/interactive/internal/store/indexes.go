package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func EnsureIndexes(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	if err := indexes.EnsureUniqueFields(ctx, db.Collection("interactive-video-graphs"), "videoUuid"); err != nil {
		return err
	}
	if _, err := db.Collection("interactive-ending-stats").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "videoUuid", Value: 1}, {Key: "endingCode", Value: 1}},
		Options: options.Index().SetName("videoUuid_endingCode_unique").SetUnique(true),
	}); err != nil {
		return err
	}
	if _, err := db.Collection("interactive-user-endings").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "videoUuid", Value: 1}, {Key: "accountId", Value: 1}, {Key: "endingCode", Value: 1}},
		Options: options.Index().SetName("videoUuid_accountId_endingCode_unique").SetUnique(true),
	}); err != nil {
		return err
	}
	if readIndexes, ok := indexes.(interface {
		EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
	}); ok {
		if err := readIndexes.EnsureReadIndex(ctx, db.Collection("interactive-user-endings"), "videoUuid", "accountId"); err != nil {
			return err
		}
	}
	return nil
}

func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "interactive-video",
		Order:    52,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection), docconn.Adapters{})
		},
	}
}
