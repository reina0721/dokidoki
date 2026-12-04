// Package videosearch defines the ranked search and acknowledged public-video
// projection capabilities used by an edition.
package videosearch

import (
	"context"
	"encoding/json"
)

type Query struct{ Keyword string }
type Candidates struct{ IDs []int64 }

// Projection preserves three distinct source values: missing (nil), explicit
// JSON null, and present JSON of any type. VideoID is the logical video key.
type Projection struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}
type CandidateReader interface {
	Enabled() bool
	Candidates(context.Context, Query) (Candidates, error)
}

// Successful mutations are visible to subsequent candidates reads. Delete
// removes all representations of the logical video, regardless of backend key.
type ProjectionWriter interface {
	Enabled() bool
	Publish(context.Context, Projection) error
	Delete(context.Context, int64) error
}
