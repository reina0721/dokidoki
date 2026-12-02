package api

import "context"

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
