// Package httpapi implements the HTTP transport handlers and wire DTOs for domains.search.
package httpapi

import (
	"maps"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/queryparser"
)

type ParsedQueryDTO struct {
	Keyword      string   `json:"keyword"`
	AuthorUID    *int64   `json:"authorUid,omitempty"`
	ExactPhrases []string `json:"exactPhrases,omitempty"`
	ExcludeTerms []string `json:"excludeTerms,omitempty"`
	Topics       []string `json:"topics,omitempty"`
}

type DirectMatchDTO struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	VideoID   int64  `json:"videoId,omitempty"`
	ArticleNo int64  `json:"articleNo,omitempty"`
	ShortCode string `json:"shortCode,omitempty"`
	Title     string `json:"title,omitempty"`
	CoverURL  string `json:"coverUrl,omitempty"`
	AuthorUID int64  `json:"authorUid,omitempty"`
	CircleID  string `json:"circleId,omitempty"`
	MatchType string `json:"matchType"`
}

type SearchHitDTO struct {
	ID              string         `json:"id"`
	Kind            string         `json:"kind"`
	ShortCode       string         `json:"shortCode,omitempty"`
	Score           float64        `json:"score"`
	Title           string         `json:"title"`
	Snippet         string         `json:"snippet,omitempty"`
	CoverURL        string         `json:"coverUrl,omitempty"`
	AuthorUID       int64          `json:"authorUid,omitempty"`
	Partition       string         `json:"partition,omitempty"`
	SubPartition    string         `json:"subPartition,omitempty"`
	Tags            []string       `json:"tags,omitempty"`
	HasSubtitles    bool           `json:"hasSubtitles,omitempty"`
	DurationSeconds float64        `json:"durationSeconds,omitempty"`
	Views           int64          `json:"views,omitempty"`
	DanmakuCount    int64          `json:"danmakuCount,omitempty"`
	FavoriteCount   int64          `json:"favoriteCount,omitempty"`
	PublishedAt     string         `json:"publishedAt,omitempty"`
	Extra           map[string]any `json:"extra,omitempty"`
}

type SearchResponseDTO struct {
	Query       string          `json:"query"`
	Parsed      ParsedQueryDTO  `json:"parsed"`
	DirectMatch *DirectMatchDTO `json:"directMatch,omitempty"`
	Hits        []SearchHitDTO  `json:"hits"`
	Total       int64           `json:"total"`
	TookMs      int64           `json:"tookMs"`
	Degraded    bool            `json:"degraded"`
	Source      string          `json:"source"`
}

type SuggestItemDTO struct {
	Text   string  `json:"text"`
	Source string  `json:"source"`
	Score  float64 `json:"score"`
}

type SuggestResponseDTO struct {
	Query              string           `json:"query"`
	Suggestions        []SuggestItemDTO `json:"suggestions"`
	DidYouMean         string           `json:"didYouMean,omitempty"`
	DidYouMeanDistance int              `json:"didYouMeanDistance,omitempty"`
}

type SemanticSearchRequest struct {
	Query        string   `json:"query"`
	Kinds        []string `json:"kinds"`
	Alpha        *float64 `json:"alpha"`
	Limit        int      `json:"limit"`
	Partition    string   `json:"partition"`
	SubPartition string   `json:"subPartition"`
}

type SemanticHitDTO struct {
	ID           string         `json:"id"`
	Kind         string         `json:"kind"`
	Title        string         `json:"title"`
	Snippet      string         `json:"snippet,omitempty"`
	AuthorUID    int64          `json:"authorUid,omitempty"`
	Partition    string         `json:"partition,omitempty"`
	Score        float64        `json:"score"`
	LexicalScore float64        `json:"lexicalScore"`
	VectorScore  float64        `json:"vectorScore"`
	PublishedAt  string         `json:"publishedAt,omitempty"`
	Extra        map[string]any `json:"extra,omitempty"`
}

type SemanticSearchResponseDTO struct {
	Query      string           `json:"query"`
	Alpha      float64          `json:"alpha"`
	Dimensions int              `json:"dimensions"`
	Degraded   bool             `json:"degraded"`
	TookMs     int64            `json:"tookMs"`
	Hits       []SemanticHitDTO `json:"hits"`
}

type ImageSearchRequest struct {
	ImageBase64   string    `json:"imageBase64"`
	ImageHash     string    `json:"imageHash"`
	FeatureVector []float32 `json:"featureVector"`
	MaxDistance   *int      `json:"maxDistance"`
	Limit         int       `json:"limit"`
	Kinds         []string  `json:"kinds"`
}

type ImageSearchHitDTO struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Title         string  `json:"title"`
	CoverURL      string  `json:"coverUrl,omitempty"`
	AuthorUID     int64   `json:"authorUid,omitempty"`
	Partition     string  `json:"partition,omitempty"`
	ImageHash     string  `json:"imageHash,omitempty"`
	Distance      int     `json:"distance"`
	PHashDistance int     `json:"pHashDistance,omitempty"`
	DHashDistance int     `json:"dHashDistance,omitempty"`
	FeatureCosine float64 `json:"featureCosine,omitempty"`
	Score         float64 `json:"score"`
	PublishedAt   string  `json:"publishedAt,omitempty"`
}

type ImageSearchResponseDTO struct {
	QueryPHash     string              `json:"queryPHash,omitempty"`
	QueryDHash     string              `json:"queryDHash,omitempty"`
	QueryImageHash string              `json:"queryImageHash,omitempty"`
	MaxDistance    int                 `json:"maxDistance"`
	TookMs         int64               `json:"tookMs"`
	Hits           []ImageSearchHitDTO `json:"hits"`
}

type SearchHistoryItemDTO struct {
	TermID          string `json:"termId"`
	Query           string `json:"query"`
	NormalizedQuery string `json:"normalizedQuery"`
	SearchCount     int64  `json:"searchCount"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

type SearchHistoryListResponseDTO struct {
	Items    []SearchHistoryItemDTO `json:"items"`
	OptedOut bool                   `json:"optedOut"`
}

type RecordSearchHistoryRequest struct {
	Query string `json:"query"`
}

type RecordSearchHistoryResponseDTO struct {
	Recorded bool                  `json:"recorded"`
	OptedOut bool                  `json:"optedOut"`
	Item     *SearchHistoryItemDTO `json:"item,omitempty"`
}

type HotTermDTO struct {
	Rank            int     `json:"rank"`
	Query           string  `json:"query"`
	NormalizedQuery string  `json:"normalizedQuery"`
	Score           float64 `json:"score"`
	UniqueActors    int64   `json:"uniqueActors"`
	Pinned          bool    `json:"pinned"`
	PinOrder        int     `json:"pinOrder,omitempty"`
	Blocked         bool    `json:"blocked,omitempty"`
	Boost           float64 `json:"boost,omitempty"`
	UpdatedAt       string  `json:"updatedAt,omitempty"`
}

type HotBoardResponseDTO struct {
	Items     []HotTermDTO `json:"items"`
	UpdatedAt string       `json:"updatedAt,omitempty"`
}

type SchemaSyncResponseDTO struct {
	Synced             bool   `json:"synced"`
	Mode               string `json:"mode,omitempty"`
	SynonymRulesCount  int    `json:"synonymRulesCount"`
	ReindexedDocuments int    `json:"reindexedDocuments,omitempty"`
	QueuedRetries      int    `json:"queuedRetries,omitempty"`
}

type SearchKindStatDTO struct {
	Kind             string `json:"kind"`
	Documents        int64  `json:"documents"`
	WithEmbedding    int64  `json:"withEmbedding"`
	WithImageHash    int64  `json:"withImageHash"`
	SourceRegistered bool   `json:"sourceRegistered"`
}

type SearchAdminStatsDTO struct {
	EngineMode             string              `json:"engineMode"`
	EmbedderEnabled        bool                `json:"embedderEnabled"`
	DegradeToLocal         bool                `json:"degradeToLocal"`
	AutoEmbedOnIndex       bool                `json:"autoEmbedOnIndex"`
	TotalDocuments         int64               `json:"totalDocuments"`
	VectorCoveredDocuments int64               `json:"vectorCoveredDocuments"`
	ImageCoveredDocuments  int64               `json:"imageCoveredDocuments"`
	SynonymGroupsCount     int                 `json:"synonymGroupsCount"`
	HotTermsCount          int                 `json:"hotTermsCount"`
	BlockedHotTermsCount   int                 `json:"blockedHotTermsCount"`
	RegisteredSources      []string            `json:"registeredSources"`
	ByKind                 []SearchKindStatDTO `json:"byKind"`
}

type SearchAdminDocumentDTO struct {
	DocKey          string   `json:"docKey"`
	ID              string   `json:"id"`
	Kind            string   `json:"kind"`
	ShortCode       string   `json:"shortCode,omitempty"`
	Title           string   `json:"title"`
	AuthorUID       int64    `json:"authorUid,omitempty"`
	Partition       string   `json:"partition,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	Views           int64    `json:"views,omitempty"`
	HasEmbedding    bool     `json:"hasEmbedding"`
	HasImageHash    bool     `json:"hasImageHash"`
	PublishedAt     string   `json:"publishedAt,omitempty"`
	UpdatedAt       string   `json:"updatedAt,omitempty"`
}

type SynonymGroupDTO struct {
	GroupID   string   `json:"groupId"`
	Terms     []string `json:"terms"`
	Enabled   bool     `json:"enabled"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
}

type SynonymGroupInput struct {
	GroupID string   `json:"groupId"`
	Terms   []string `json:"terms"`
	Enabled *bool    `json:"enabled"`
}

type UpdateSynonymsRequest struct {
	Groups []SynonymGroupInput `json:"groups"`
}

type SynonymsResponseDTO struct {
	Groups []SynonymGroupDTO `json:"groups"`
}

type HotTermMutationInput struct {
	Query    string   `json:"query"`
	Pinned   *bool    `json:"pinned"`
	PinOrder *int     `json:"pinOrder"`
	Blocked  *bool    `json:"blocked"`
	Boost    *float64 `json:"boost"`
	Remove   bool     `json:"remove"`
}

type UpdateHotTermsRequest struct {
	Items []HotTermMutationInput `json:"items"`
}

type UpsertDocumentRequest struct {
	ID              string         `json:"id"`
	Kind            string         `json:"kind"`
	ShortCode       string         `json:"shortCode"`
	Title           string         `json:"title"`
	Body            string         `json:"body"`
	Tags            []string       `json:"tags"`
	Topics          []string       `json:"topics"`
	Pinyin          string         `json:"pinyin"`
	CoverURL        string         `json:"coverUrl"`
	AuthorAccountID string         `json:"authorAccountId"`
	AuthorUID       int64          `json:"authorUid"`
	Partition       string         `json:"partition"`
	SubPartition    string         `json:"subPartition"`
	HasSubtitles    bool           `json:"hasSubtitles"`
	DurationSeconds float64        `json:"durationSeconds"`
	Views           int64          `json:"views"`
	DanmakuCount    int64          `json:"danmakuCount"`
	FavoriteCount   int64          `json:"favoriteCount"`
	HotScore        float64        `json:"hotScore"`
	PublishedAt     int64          `json:"publishedAt"`
	Embedding       []float32      `json:"embedding"`
	ImageHash       string         `json:"imageHash"`
	ImageBase64     string         `json:"imageBase64"`
	FeatureVector   []float32      `json:"featureVector"`
	Extra           map[string]any `json:"extra"`
	Async           bool           `json:"async"`
}

type UpsertDocumentResponseDTO struct {
	Indexed         bool   `json:"indexed"`
	SourceRefreshed bool   `json:"sourceRefreshed,omitempty"`
	Queued          bool   `json:"queued,omitempty"`
	JobID           string `json:"jobId,omitempty"`
	DocKey          string `json:"docKey"`
	Kind            string `json:"kind"`
	ID              string `json:"id"`
}

func formatTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toParsedQueryDTO(p queryparser.ParsedQuery) ParsedQueryDTO {
	return ParsedQueryDTO{
		Keyword:      p.Keyword,
		AuthorUID:    p.AuthorUID,
		ExactPhrases: slices.Clone(p.ExactPhrases),
		ExcludeTerms: slices.Clone(p.ExcludeTerms),
		Topics:       slices.Clone(p.Topics),
	}
}

func toHistoryItemDTO(e api.HistoryEntry) SearchHistoryItemDTO {
	return SearchHistoryItemDTO{
		TermID:          e.TermID,
		Query:           e.Query,
		NormalizedQuery: e.NormalizedQuery,
		SearchCount:     e.SearchCount,
		CreatedAt:       formatTime(e.CreatedAt),
		UpdatedAt:       formatTime(e.UpdatedAt),
	}
}

func toSynonymGroupDTO(g api.SynonymGroup) SynonymGroupDTO {
	terms := slices.Clone(g.Terms)
	if terms == nil {
		terms = []string{}
	}
	return SynonymGroupDTO{
		GroupID:   g.GroupID,
		Terms:     terms,
		Enabled:   g.Enabled,
		UpdatedAt: formatTime(g.UpdatedAt),
	}
}

func toHotTermDTO(rank int, t api.HotTerm, includeAdminFields bool) HotTermDTO {
	display := t.DisplayQuery
	if display == "" {
		display = t.NormalizedQuery
	}
	dto := HotTermDTO{
		Rank:            rank,
		Query:           display,
		NormalizedQuery: t.NormalizedQuery,
		Score:           t.Score,
		UniqueActors:    t.UniqueActors,
		Pinned:          t.Pinned,
		UpdatedAt:       formatTime(t.UpdatedAt),
	}
	if t.Pinned {
		dto.PinOrder = t.PinOrder
	}
	if includeAdminFields {
		dto.Blocked = t.Blocked
		dto.Boost = t.Boost
	}
	return dto
}

func cloneExtra(extra map[string]any) map[string]any {
	if len(extra) == 0 {
		return nil
	}
	return maps.Clone(extra)
}
