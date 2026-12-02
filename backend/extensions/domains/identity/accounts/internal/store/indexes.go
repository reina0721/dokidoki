package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type UniqueIndexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func Ensure(ctx context.Context, db *mongo.Database, indexes UniqueIndexes) error {
	return indexes.EnsureUniqueFields(ctx, db.Collection("user-auths"), "UUID", "uid", "email", "emailLowerCase", "token")
}
