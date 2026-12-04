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
func EnsureExports(ctx context.Context, db *mongo.Database, indexes ReadViews) error {
	if err := indexes.EnsureReadProjection(ctx, db, roleView, "user-auths", "_id", "uid", "UUID", "roles"); err != nil {
		return err
	}
	return indexes.EnsureReadProjection(ctx, db, reviewView, "user-auths", "_id", "uid", "UUID", "userCreateDateTime", "roles", "email", "totalCount")
}

type ReadViews interface {
	EnsureReadProjection(context.Context, *mongo.Database, string, string, ...string) error
}
