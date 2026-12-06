// Package search defines vendor-neutral contracts for federated cross-genre
// full-text indexing, hybrid semantic vector search, autocomplete, and embeddings.
package search

import "context"

// Document is the unified cross-genre search projection indexed across engines.
type Document struct {
	ID              string         `json:"id"`
	Kind            string         `json:"kind"`
	Title           string         `json:"title"`
	Body            string         `json:"body,omitempty"`
	Tags            []string       `json:"tags,omitempty"`
	Pinyin          string         `json:"pinyin,omitempty"`
	AuthorAccountID string         `json:"authorAccountId,omitempty"`
	AuthorUID       int64          `json:"authorUid,omitempty"`
	Partition       string         `json:"partition,omitempty"`
	SubPartition    string         `json:"subPartition,omitempty"`
	HasSubtitles    bool           `json:"hasSubtitles,omitempty"`
	DurationSeconds float64        `json:"durationSeconds,omitempty"`
	Views           int64          `json:"views,omitempty"`
	DanmakuCount    int64          `json:"danmakuCount,omitempty"`
	FavoriteCount   int64          `json:"favoriteCount,omitempty"`
	HotScore        float64        `json:"hotScore,omitempty"`
	PublishedAt     int64          `json:"publishedAt"`
	Embedding       []float32      `json:"embedding,omitempty"`
	ImageHash       string         `json:"imageHash,omitempty"`
	Extra           map[string]any `json:"extra,omitempty"`
}

// Query carries structured multi-dimensional search filters, sorting, and optional vector query.
type Query struct {
	Keyword       string
	Kinds         []string
	AuthorUID     *int64
	ExactPhrases  []string
	ExcludeTerms  []string
	Partition     string
	SubPartition  string
	HasSubtitles  *bool
	MinDuration   *float64
	MaxDuration   *float64
	PublishedFrom *int64
	PublishedTo   *int64
	SortBy        string // "relevance", "views", "latest", "danmaku", "favorites"
	Page          int
	PageSize      int
	Vector        []float32
	VectorAlpha   float64
}

// Hit represents one ranked search match.
type Hit struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Score       float64        `json:"score"`
	Title       string         `json:"title"`
	Snippet     string         `json:"snippet,omitempty"`
	AuthorUID   int64          `json:"authorUid,omitempty"`
	PublishedAt int64          `json:"publishedAt"`
	Extra       map[string]any `json:"extra,omitempty"`
}

// SearchResult aggregates paginated hits and engine telemetry.
type SearchResult struct {
	Hits     []Hit `json:"hits"`
	Total    int64 `json:"total"`
	TookMs   int64 `json:"tookMs"`
	Degraded bool  `json:"degraded,omitempty"`
}

// IndexClient is the vendor-neutral federated search index port ("search.index@1").
type IndexClient interface {
	Enabled() bool
	EnsureSchema(ctx context.Context, synonyms []string) error
	Upsert(ctx context.Context, doc Document) error
	Delete(ctx context.Context, kind, id string) error
	Search(ctx context.Context, q Query) (SearchResult, error)
	Suggest(ctx context.Context, prefix string, limit int) ([]string, error)
}

// Embedder computes dense semantic vectors for text paragraphs ("search.embedder@1").
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Dimensions() int
}
