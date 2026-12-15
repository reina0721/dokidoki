// Package api defines the public domain models, constants, errors, and narrow
// storage/indexing interfaces for domains.search without transport wire tags or driver dependencies.
package api

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
)

const (
	KindAll          = "all"
	KindVideo        = "video"
	KindMoment       = "moment"
	KindArticle      = "article"
	KindQA           = "qa"
	KindPost         = "post"
	KindUser         = "user"
	KindFavorite     = "favorite"
	KindLive         = "live"
	KindEntry        = "entry"
	KindTopic        = "topic"
	KindSubtitle     = "subtitle"
	KindIllustration = "illustration"
	KindManga        = "manga"
	KindPhoto        = "photo"
	KindPoll         = "poll"
	KindDebate       = "debate"
	KindForm         = "form"
	KindTag          = "tag"

	SortRelevance = "relevance"
	SortViews     = "views"
	SortLatest    = "latest"
	SortDanmaku   = "danmaku"
	SortFavorites = "favorites"

	DurationUnder10m = "under_10m"
	Duration10mTo30m = "10m_30m"
	Duration30mTo60m = "30m_60m"
	DurationOver60m  = "over_60m"

	JobKindIndexDocument      = "search.index-document"
	JobKindRefreshHotBoard    = "search.refresh-hot-board"
	ScheduleIDRefreshHotBoard = "search.refresh-hot-board-schedule"
)

var (
	ErrNotFound            = errors.New("search document not found")
	ErrHistoryNotFound     = errors.New("search history entry not found")
	ErrInvalidKind         = errors.New("invalid search content kind")
	ErrInvalidInput        = errors.New("invalid search input")
	ErrUnavailable         = errors.New("search storage unavailable")
	ErrIndexDisabled       = errors.New("external search index unavailable")
	ErrEmbedderUnavailable = errors.New("semantic embedding provider unavailable")
	ErrInvalidImage        = errors.New("invalid or unsupported image payload")
)

// AllKinds returns all 18 supported cross-genre search kinds in canonical order.
func AllKinds() []string {
	return []string{
		KindVideo,
		KindMoment,
		KindArticle,
		KindQA,
		KindPost,
		KindUser,
		KindFavorite,
		KindLive,
		KindEntry,
		KindTopic,
		KindSubtitle,
		KindIllustration,
		KindManga,
		KindPhoto,
		KindPoll,
		KindDebate,
		KindForm,
		KindTag,
	}
}

// NormalizeKind normalizes and validates a search content kind (including "all").
func NormalizeKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", KindAll:
		return KindAll, true
	case KindVideo, "videos":
		return KindVideo, true
	case KindMoment, "moments":
		return KindMoment, true
	case KindArticle, "articles":
		return KindArticle, true
	case KindQA:
		return KindQA, true
	case KindPost, "posts", "circle_post":
		return KindPost, true
	case KindUser, "users":
		return KindUser, true
	case KindFavorite, "favorites", "collection":
		return KindFavorite, true
	case KindLive:
		return KindLive, true
	case KindEntry, "entries", "wiki":
		return KindEntry, true
	case KindTopic, "topics":
		return KindTopic, true
	case KindSubtitle, "subtitles":
		return KindSubtitle, true
	case KindIllustration, "illustrations":
		return KindIllustration, true
	case KindManga:
		return KindManga, true
	case KindPhoto, "photos":
		return KindPhoto, true
	case KindPoll, "polls":
		return KindPoll, true
	case KindDebate, "debates":
		return KindDebate, true
	case KindForm, "forms":
		return KindForm, true
	case KindTag, "tags":
		return KindTag, true
	default:
		return "", false
	}
}

// NormalizeSort normalizes and validates a search sort order.
func NormalizeSort(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", SortRelevance:
		return SortRelevance, true
	case SortViews, "view", "plays":
		return SortViews, true
	case SortLatest, "newest", "time":
		return SortLatest, true
	case SortDanmaku:
		return SortDanmaku, true
	case SortFavorites, "favorite", "favs":
		return SortFavorites, true
	default:
		return "", false
	}
}

// DurationBucketBounds resolves a named duration bucket into inclusive/exclusive
// second boundaries matching API semantics:
//   - under_10m: < 600s
//   - 10m_30m:   600..1800s
//   - 30m_60m:   1800..3600s
//   - over_60m:  > 3600s
func DurationBucketBounds(bucket string) (minSec *float64, maxSec *float64, ok bool) {
	switch strings.ToLower(strings.TrimSpace(bucket)) {
	case "":
		return nil, nil, true
	case DurationUnder10m:
		hi := 599.999
		return nil, &hi, true
	case Duration10mTo30m:
		lo := 600.0
		hi := 1800.0
		return &lo, &hi, true
	case Duration30mTo60m:
		lo := 1800.0
		hi := 3600.0
		return &lo, &hi, true
	case DurationOver60m:
		lo := 3600.001
		return &lo, nil, true
	default:
		return nil, nil, false
	}
}

// MakeDocKey builds the canonical composite identity "<kind>:<id>".
func MakeDocKey(kind, id string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	i := strings.TrimSpace(id)
	if k == "" || i == "" {
		return ""
	}
	return k + ":" + i
}

// SearchDocument is the persisted local cross-genre search projection stored in search-documents.
type SearchDocument struct {
	DocKey          string
	ID              string
	Kind            string
	ShortCode       string
	Title           string
	NormalizedTitle string
	Body            string
	NormalizedBody  string
	Tags            []string
	Topics          []string
	Pinyin          string
	CoverURL        string
	AuthorAccountID string
	AuthorUID       int64
	Partition       string
	SubPartition    string
	HasSubtitles    bool
	DurationSeconds float64
	Views           int64
	DanmakuCount    int64
	FavoriteCount   int64
	HotScore        float64
	PublishedAt     int64
	UpdatedAt       int64
	Embedding       []float32
	ImageHash       string
	PHash           uint64
	HasPHash        bool
	DHash           uint64
	HasDHash        bool
	FeatureVector   []float32
	Extra           map[string]any
}

// DocumentFilter constrains candidate document retrieval from local storage.
type DocumentFilter struct {
	Kinds         []string
	AuthorUID     *int64
	Partition     string
	SubPartition  string
	HasSubtitles  *bool
	MinDuration   *float64
	MaxDuration   *float64
	PublishedFrom *int64
	PublishedTo   *int64
	Topics        []string
	RequireVector bool
	RequireImage  bool
	Limit         int
}

// SynonymGroup represents one curated equivalence set of search synonyms.
type SynonymGroup struct {
	GroupID         string
	Terms           []string
	NormalizedTerms []string
	Enabled         bool
	UpdatedAt       int64
}

// HistoryEntry records one user's deduplicated recent search query.
type HistoryEntry struct {
	TermID          string
	AccountID       string
	Query           string
	NormalizedQuery string
	SearchCount     int64
	CreatedAt       int64
	UpdatedAt       int64
}

// HotEvent captures one actor-deduplicated search occurrence inside an hourly bucket.
type HotEvent struct {
	BucketHour      int64
	Query           string
	NormalizedQuery string
	ActorKey        string
	CreatedAt       int64
}

// HotTerm represents one ranked or curated term on the real-time hot search board.
type HotTerm struct {
	NormalizedQuery string
	DisplayQuery    string
	Score           float64
	UniqueActors    int64
	Pinned          bool
	PinOrder        int
	Blocked         bool
	Boost           float64
	UpdatedAt       int64
}

// HotTermMutation updates editorial pin/block/boost rules for one hot-search term.
type HotTermMutation struct {
	Query           string
	NormalizedQuery string
	Pinned          *bool
	PinOrder        *int
	Blocked         *bool
	Boost           *float64
	Remove          bool
}

// ExportBundle aggregates a user's personal search records for data export.
type ExportBundle struct {
	SearchHistory []HistoryEntry
}

// Indexer is the narrow write port exposed via search.indexer@1.
type Indexer interface {
	UpsertDocument(ctx context.Context, doc search.Document) error
	DeleteDocument(ctx context.Context, kind, id string) error
}

// Store is the internal storage contract owned by domains.search.
type Store interface {
	UpsertDocument(ctx context.Context, doc SearchDocument) error
	DeleteDocument(ctx context.Context, kind, id string) (bool, error)
	GetDocument(ctx context.Context, kind, id string) (SearchDocument, bool, error)
	ListDocuments(ctx context.Context, filter DocumentFilter) ([]SearchDocument, error)
	ScanDocuments(ctx context.Context, kinds []string, afterDocKey string, limit int) ([]SearchDocument, error)

	ListSynonyms(ctx context.Context, onlyEnabled bool) ([]SynonymGroup, error)
	ReplaceSynonyms(ctx context.Context, groups []SynonymGroup, nowMillis int64) ([]SynonymGroup, error)

	UpsertHistory(ctx context.Context, accountID, query, normalizedQuery string, maxPerUser int, nowMillis int64) (HistoryEntry, error)
	ListHistory(ctx context.Context, accountID string, limit int) ([]HistoryEntry, error)
	DeleteHistoryByTermID(ctx context.Context, accountID, termID string) (bool, error)
	ClearHistory(ctx context.Context, accountID string) error

	RecordHotEvent(ctx context.Context, ev HotEvent) (bool, error)
	ListHotEventsSince(ctx context.Context, minBucketHour int64, limit int) ([]HotEvent, error)
	ListHotBoard(ctx context.Context, includeBlocked bool, limit int) ([]HotTerm, error)
	ReplaceComputedHotBoard(ctx context.Context, computed []HotTerm, nowMillis int64) error
	ApplyHotTermMutations(ctx context.Context, mutations []HotTermMutation, nowMillis int64) ([]HotTerm, error)

	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
