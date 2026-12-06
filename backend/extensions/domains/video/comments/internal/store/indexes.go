package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureCommentIndexes(indexes Indexes) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		comments := db.Collection("video-comments")
		if err := indexes.EnsureIndexes(ctx, comments, true, []string{"commentId"}, []string{"videoUuid", "floor"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, comments, false, []string{"videoUuid", "createdAt"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection("removed-video-comments"), true, []string{"commentId"}); err != nil {
			return err
		}
		if err := indexes.EnsureIndexes(ctx, db.Collection("video-comment-votes"), true, []string{"commentId", "accountId"}); err != nil {
			return err
		}
		return indexes.EnsureIndexes(ctx, db.Collection("video-comment-votes"), false, []string{"commentId", "direction"})
	}
}
