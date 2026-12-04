package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type UniqueIndexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func Ensure(ctx context.Context, db *mongo.Database, indexes UniqueIndexes) error {
	if err := indexes.EnsureUniqueFields(ctx, db.Collection("user-auths"), "UUID", "uid", "email", "emailLowerCase"); err != nil {
		return err
	}
	sess := db.Collection("user_sessions")
	if err := indexes.EnsureUniqueFields(ctx, sess, "sessionId", "tokenHash"); err != nil {
		return err
	}
	_, err := sess.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "revokedAt", Value: 1}},
		Options: options.Index().SetName("account_active_sessions"),
	})
	return err
}
