package feed

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const Name = "video_feed_public_v1"

type Source struct{}

func (Source) FeedVideoSourceV1() string { return Name }

type Exports interface {
	EnsureBooleanReadProjection(context.Context, *mongo.Database, string, string, string, bool, ...string) error
}

func Ensure(ctx context.Context, db *mongo.Database, exports Exports) error {
	return exports.EnsureBooleanReadProjection(ctx, db, Name, "videos", "pendingReview", false, "_id", "uploaderUUID", "videoId", "description", "duration", "editDateTime", "image", "title", "uploadDate", "uploaderId", "watchedCount")
}
