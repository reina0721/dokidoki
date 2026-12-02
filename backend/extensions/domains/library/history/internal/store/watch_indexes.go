package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureLookup(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		return indexes.EnsureIndexes(ctx, db.Collection("video-watch-records"), false, []string{"UUID"}, []string{"uid"}, []string{"videoId"}, []string{"watchDateTime"})
	}
}
