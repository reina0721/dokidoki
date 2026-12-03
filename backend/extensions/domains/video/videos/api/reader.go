package api

import (
	"context"
	"errors"
)

// Reader returns only the projected fields for the requested video view.
type Reader interface {
	Home(ctx context.Context, viewerUID int64, bootstrapHint string) ([]map[string]any, error)
	Exists(ctx context.Context, id int64) bool
	Detail(ctx context.Context, id int64) (map[string]any, error)
	ByAuthor(ctx context.Context, uid int64) ([]map[string]any, error)
	ByKeywords(ctx context.Context, ids []int64) ([]map[string]any, error)
	ByTags(ctx context.Context, ids []float64) ([]map[string]any, error)
	PendingVideoList(ctx context.Context) ([]map[string]any, error)
}

var ErrNotFound = errors.New("video not found")

// PostingAuthor identifies the uploader for the discussion policy, including pending videos.
type PostingAuthor interface {
	PostingAuthor(ctx context.Context, videoID float64) (string, error)
}

// Views distinguishes a missing video from a failed query for each lookup.
type Views interface {
	Home(context.Context, int64, string) ([]map[string]any, error)
	ExistsResult(context.Context, int64) (bool, error)
	FindDetail(context.Context, int64) (map[string]any, bool, error)
	ByAuthor(context.Context, int64) ([]map[string]any, error)
	ByKeywords(context.Context, []int64) ([]map[string]any, error)
	ByTags(context.Context, []float64) ([]map[string]any, error)
	PendingVideoList(context.Context) ([]map[string]any, error)
}
