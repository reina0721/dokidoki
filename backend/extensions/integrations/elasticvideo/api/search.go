package api

import (
	"context"
	"encoding/json"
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

type Query = struct{ Keyword string }
type Candidates = struct{ IDs []int64 }
type CandidateReader interface {
	Enabled() bool
	Candidates(context.Context, Query) (Candidates, error)
}

// Projection keeps an absent field distinct from a stored JSON null.
type Projection = struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}
type ProjectionWriter interface {
	Enabled() bool
	Publish(context.Context, Projection) error
	Delete(context.Context, int64) error
}
