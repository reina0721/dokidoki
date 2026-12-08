package store

import (
	"maps"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
)

type searchDocumentDoc struct {
	DocKey          string         `store:"docKey"`
	ID              string         `store:"id"`
	Kind            string         `store:"kind"`
	ShortCode       string         `store:"shortCode,omitempty"`
	Title           string         `store:"title"`
	NormalizedTitle string         `store:"normalizedTitle"`
	Body            string         `store:"body,omitempty"`
	NormalizedBody  string         `store:"normalizedBody,omitempty"`
	Tags            []string       `store:"tags,omitempty"`
	Topics          []string       `store:"topics,omitempty"`
	Pinyin          string         `store:"pinyin,omitempty"`
	CoverURL        string         `store:"coverUrl,omitempty"`
	AuthorAccountID string         `store:"authorAccountId,omitempty"`
	AuthorUID       int64          `store:"authorUid,omitempty"`
	Partition       string         `store:"partition,omitempty"`
	SubPartition    string         `store:"subPartition,omitempty"`
	HasSubtitles    bool           `store:"hasSubtitles,omitempty"`
	DurationSeconds float64        `store:"durationSeconds,omitempty"`
	Views           int64          `store:"views,omitempty"`
	DanmakuCount    int64          `store:"danmakuCount,omitempty"`
	FavoriteCount   int64          `store:"favoriteCount,omitempty"`
	HotScore        float64        `store:"hotScore,omitempty"`
	PublishedAt     int64          `store:"publishedAt"`
	UpdatedAt       int64          `store:"updatedAt"`
	Embedding       []float32      `store:"embedding,omitempty"`
	HasEmbedding    bool           `store:"hasEmbedding"`
	ImageHash       string         `store:"imageHash,omitempty"`
	PHashBits       int64          `store:"pHashBits,omitempty"`
	HasPHash        bool           `store:"hasPHash,omitempty"`
	DHashBits       int64          `store:"dHashBits,omitempty"`
	HasDHash        bool           `store:"hasDHash,omitempty"`
	FeatureVector   []float32      `store:"featureVector,omitempty"`
	HasImage        bool           `store:"hasImage"`
	Extra           map[string]any `store:"extra,omitempty"`
}

func fromAPIDocument(d api.SearchDocument) searchDocumentDoc {
	return searchDocumentDoc{
		DocKey:          d.DocKey,
		ID:              d.ID,
		Kind:            d.Kind,
		ShortCode:       d.ShortCode,
		Title:           d.Title,
		NormalizedTitle: d.NormalizedTitle,
		Body:            d.Body,
		NormalizedBody:  d.NormalizedBody,
		Tags:            slices.Clone(d.Tags),
		Topics:          slices.Clone(d.Topics),
		Pinyin:          d.Pinyin,
		CoverURL:        d.CoverURL,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Partition:       d.Partition,
		SubPartition:    d.SubPartition,
		HasSubtitles:    d.HasSubtitles,
		DurationSeconds: d.DurationSeconds,
		Views:           d.Views,
		DanmakuCount:    d.DanmakuCount,
		FavoriteCount:   d.FavoriteCount,
		HotScore:        d.HotScore,
		PublishedAt:     d.PublishedAt,
		UpdatedAt:       d.UpdatedAt,
		Embedding:       slices.Clone(d.Embedding),
		HasEmbedding:    len(d.Embedding) > 0,
		ImageHash:       d.ImageHash,
		PHashBits:       int64(d.PHash),
		HasPHash:        d.HasPHash,
		DHashBits:       int64(d.DHash),
		HasDHash:        d.HasDHash,
		FeatureVector:   slices.Clone(d.FeatureVector),
		HasImage:        d.HasPHash || d.HasDHash || d.ImageHash != "" || len(d.FeatureVector) > 0,
		Extra:           maps.Clone(d.Extra),
	}
}

func toAPIDocument(d searchDocumentDoc) api.SearchDocument {
	return api.SearchDocument{
		DocKey:          d.DocKey,
		ID:              d.ID,
		Kind:            d.Kind,
		ShortCode:       d.ShortCode,
		Title:           d.Title,
		NormalizedTitle: d.NormalizedTitle,
		Body:            d.Body,
		NormalizedBody:  d.NormalizedBody,
		Tags:            slices.Clone(d.Tags),
		Topics:          slices.Clone(d.Topics),
		Pinyin:          d.Pinyin,
		CoverURL:        d.CoverURL,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Partition:       d.Partition,
		SubPartition:    d.SubPartition,
		HasSubtitles:    d.HasSubtitles,
		DurationSeconds: d.DurationSeconds,
		Views:           d.Views,
		DanmakuCount:    d.DanmakuCount,
		FavoriteCount:   d.FavoriteCount,
		HotScore:        d.HotScore,
		PublishedAt:     d.PublishedAt,
		UpdatedAt:       d.UpdatedAt,
		Embedding:       slices.Clone(d.Embedding),
		ImageHash:       d.ImageHash,
		PHash:           uint64(d.PHashBits),
		HasPHash:        d.HasPHash,
		DHash:           uint64(d.DHashBits),
		HasDHash:        d.HasDHash,
		FeatureVector:   slices.Clone(d.FeatureVector),
		Extra:           maps.Clone(d.Extra),
	}
}

type synonymGroupDoc struct {
	GroupID         string   `store:"groupId"`
	Terms           []string `store:"terms"`
	NormalizedTerms []string `store:"normalizedTerms"`
	Enabled         bool     `store:"enabled"`
	UpdatedAt       int64    `store:"updatedAt"`
}

func fromAPISynonym(g api.SynonymGroup) synonymGroupDoc {
	return synonymGroupDoc{
		GroupID:         g.GroupID,
		Terms:           slices.Clone(g.Terms),
		NormalizedTerms: slices.Clone(g.NormalizedTerms),
		Enabled:         g.Enabled,
		UpdatedAt:       g.UpdatedAt,
	}
}

func toAPISynonym(d synonymGroupDoc) api.SynonymGroup {
	return api.SynonymGroup{
		GroupID:         d.GroupID,
		Terms:           slices.Clone(d.Terms),
		NormalizedTerms: slices.Clone(d.NormalizedTerms),
		Enabled:         d.Enabled,
		UpdatedAt:       d.UpdatedAt,
	}
}

type userHistoryDoc struct {
	TermID          string `store:"termId"`
	AccountID       string `store:"accountId"`
	Query           string `store:"query"`
	NormalizedQuery string `store:"normalizedQuery"`
	SearchCount     int64  `store:"searchCount"`
	CreatedAt       int64  `store:"createdAt"`
	UpdatedAt       int64  `store:"updatedAt"`
}

func toAPIHistory(d userHistoryDoc) api.HistoryEntry {
	return api.HistoryEntry{
		TermID:          d.TermID,
		AccountID:       d.AccountID,
		Query:           d.Query,
		NormalizedQuery: d.NormalizedQuery,
		SearchCount:     d.SearchCount,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

type hotEventDoc struct {
	BucketHour      int64     `store:"bucketHour"`
	Query           string    `store:"query"`
	NormalizedQuery string    `store:"normalizedQuery"`
	ActorKey        string    `store:"actorKey"`
	CreatedAt       int64     `store:"createdAt"`
	ExpiresAtDate   time.Time `store:"expiresAtDate"`
}

func toAPIHotEvent(d hotEventDoc) api.HotEvent {
	return api.HotEvent{
		BucketHour:      d.BucketHour,
		Query:           d.Query,
		NormalizedQuery: d.NormalizedQuery,
		ActorKey:        d.ActorKey,
		CreatedAt:       d.CreatedAt,
	}
}

type hotTermDoc struct {
	NormalizedQuery string  `store:"normalizedQuery"`
	DisplayQuery    string  `store:"displayQuery"`
	Score           float64 `store:"score"`
	UniqueActors    int64   `store:"uniqueActors"`
	Pinned          bool    `store:"pinned"`
	PinOrder        int     `store:"pinOrder"`
	Blocked         bool    `store:"blocked"`
	Boost           float64 `store:"boost"`
	UpdatedAt       int64   `store:"updatedAt"`
}

func fromAPIHotTerm(t api.HotTerm) hotTermDoc {
	return hotTermDoc{
		NormalizedQuery: t.NormalizedQuery,
		DisplayQuery:    t.DisplayQuery,
		Score:           t.Score,
		UniqueActors:    t.UniqueActors,
		Pinned:          t.Pinned,
		PinOrder:        t.PinOrder,
		Blocked:         t.Blocked,
		Boost:           t.Boost,
		UpdatedAt:       t.UpdatedAt,
	}
}

func toAPIHotTerm(d hotTermDoc) api.HotTerm {
	return api.HotTerm{
		NormalizedQuery: d.NormalizedQuery,
		DisplayQuery:    d.DisplayQuery,
		Score:           d.Score,
		UniqueActors:    d.UniqueActors,
		Pinned:          d.Pinned,
		PinOrder:        d.PinOrder,
		Blocked:         d.Blocked,
		Boost:           d.Boost,
		UpdatedAt:       d.UpdatedAt,
	}
}
