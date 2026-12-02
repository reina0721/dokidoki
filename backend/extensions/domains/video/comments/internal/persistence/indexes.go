package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func Ensure(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	for _, name := range []string{"video-comments", "removed-video-comments"} {
		if err := indexes.EnsureUniqueFields(ctx, db.Collection(name), "commentRoute"); err != nil {
			return err
		}
	}
	if readIndexes, ok := indexes.(interface {
		EnsureReadIndex(context.Context, *mongo.Collection, ...string) error
	}); ok {
		if err := readIndexes.EnsureReadIndex(ctx, db.Collection("video-comments"), "videoId", "commentIndex"); err != nil {
			return err
		}
		for _, name := range []string{"video-comment-upvotes", "video-comment-downvotes"} {
			if err := readIndexes.EnsureReadIndex(ctx, db.Collection(name), "commentId", "UUID", "invalidFlag"); err != nil {
				return err
			}
		}
	}
	return nil
}
