//go:build !dokidoki_independent_store

// Package api defines the selected comments list capability.
package api

import "context"

type Reader interface {
	Comments(ctx context.Context, id, page, size int64, uuid, token string) ([]map[string]any, int64, error)
}
