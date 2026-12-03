//go:build !dokidoki_independent_store

// Package api defines the selected danmaku list capability.
package api

import "context"

type Reader interface {
	Danmaku(ctx context.Context, videoID, uid int64, hint string) ([]map[string]any, error)
}
