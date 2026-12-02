package api

import (
	"context"
)

// Reader searches the configured video index and returns KVIDs in relevance order.
type Reader interface {
	Enabled() bool
	Search(context.Context, string) ([]int64, error)
}

// Writer acknowledges synchronous changes to the same physical video index.
type Writer interface {
	Enabled() bool
	Put(context.Context, int64, map[string]any) error
	Delete(context.Context, int64) error
}
