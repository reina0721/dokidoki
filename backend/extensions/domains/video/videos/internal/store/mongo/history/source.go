package history

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Source struct{}

func (Source) HistoryVideoSourceV1() string { return "video_history_v1" }

type Views interface {
	EnsureReadProjection(context.Context, *mongo.Database, string, string, ...string) error
}

func Ensure(ctx context.Context, db *mongo.Database, views Views) error {
	return views.EnsureReadProjection(ctx, db, "video_history_v1", "videos", "videoId", "uploaderId", "title", "image", "uploadDate", "watchedCount", "duration", "description")
}
