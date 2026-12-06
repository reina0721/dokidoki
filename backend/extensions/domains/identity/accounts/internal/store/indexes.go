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
	auths := db.Collection("user-auths")
	if err := indexes.EnsureUniqueFields(ctx, auths, "UUID", "uid", "email", "emailLowerCase"); err != nil {
		return err
	}
	if _, err := auths.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "restrictionState", Value: 1}, {Key: "restrictedAt", Value: -1}, {Key: "uid", Value: 1}},
		Options: options.Index().SetName("account_restriction_state"),
	}); err != nil {
		return err
	}
	sess := db.Collection("user_sessions")
	if err := indexes.EnsureUniqueFields(ctx, sess, "sessionId", "tokenHash"); err != nil {
		return err
	}
	if _, err := sess.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "revokedAt", Value: 1}},
			Options: options.Index().SetName("account_active_sessions"),
		},
		{
			Keys:    bson.D{{Key: "expiresAtDate", Value: 1}},
			Options: options.Index().SetName("session_expires_ttl").SetExpireAfterSeconds(0),
		},
	}); err != nil {
		return err
	}
	return nil
}
