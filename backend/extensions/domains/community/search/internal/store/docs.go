package store

import (
	"maps"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
)

type searchDocumentDoc struct {
	DocKey          string         `bson:"docKey"`
	ID              string         `bson:"id"`
	Kind            string         `bson:"kind"`
	ShortCode       string         `bson:"shortCode,omitempty"`
	Title           string         `bson:"title"`
	NormalizedTitle string         `bson:"normalizedTitle"`
	Body            string         `bson:"body,omitempty"`
	NormalizedBody  string         `bson:"normalizedBody,omitempty"`
	Tags            []string       `bson:"tags,omitempty"`
	Topics          []string       `bson:"topics,omitempty"`
	Pinyin          string         `bson:"pinyin,omitempty"`
	CoverURL        string         `bson:"coverUrl,omitempty"`
	AuthorAccountID string         `bson:"authorAccountId,omitempty"`
	AuthorUID       int64          `bson:"authorUid,omitempty"`
	Partition       string         `bson:"partition,omitempty"`
	SubPartition    string         `bson:"subPartition,omitempty"`
	HasSubtitles    bool           `bson:"hasSubtitles,omitempty"`
	DurationSeconds float64        `bson:"durationSeconds,omitempty"`
	Views           int64          `bson:"views,omitempty"`
	DanmakuCount    int64          `bson:"danmakuCount,omitempty"`
	FavoriteCount   int64          `bson:"favoriteCount,omitempty"`
	HotScore        float64        `bson:"hotScore,omitempty"`
	PublishedAt     int64          `bson:"publishedAt"`
	UpdatedAt       int64          `bson:"updatedAt"`
	Embedding       []float32      `bson:"embedding,omitempty"`
	HasEmbedding    bool           `bson:"hasEmbedding"`
	ImageHash       string         `bson:"imageHash,omitempty"`
	PHashBits       int64          `bson:"pHashBits,omitempty"`
	HasPHash        bool           `bson:"hasPHash,omitempty"`
	DHashBits       int64          `bson:"dHashBits,omitempty"`
	HasDHash        bool           `bson:"hasDHash,omitempty"`
	FeatureVector   []float32      `bson:"featureVector,omitempty"`
	HasImage        bool           `bson:"hasImage"`
	Extra           map[string]any `bson:"extra,omitempty"`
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
	GroupID         string   `bson:"groupId"`
	Terms           []string `bson:"terms"`
	NormalizedTerms []string `bson:"normalizedTerms"`
	Enabled         bool     `bson:"enabled"`
	UpdatedAt       int64    `bson:"updatedAt"`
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
	TermID          string `bson:"termId"`
	AccountID       string `bson:"accountId"`
	Query           string `bson:"query"`
	NormalizedQuery string `bson:"normalizedQuery"`
	SearchCount     int64  `bson:"searchCount"`
	CreatedAt       int64  `bson:"createdAt"`
	UpdatedAt       int64  `bson:"updatedAt"`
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
	BucketHour      int64     `bson:"bucketHour"`
	Query           string    `bson:"query"`
	NormalizedQuery string    `bson:"normalizedQuery"`
	ActorKey        string    `bson:"actorKey"`
	CreatedAt       int64     `bson:"createdAt"`
	ExpiresAtDate   time.Time `bson:"expiresAtDate"`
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
	NormalizedQuery string  `bson:"normalizedQuery"`
	DisplayQuery    string  `bson:"displayQuery"`
	Score           float64 `bson:"score"`
	UniqueActors    int64   `bson:"uniqueActors"`
	Pinned          bool    `bson:"pinned"`
	PinOrder        int     `bson:"pinOrder"`
	Blocked         bool    `bson:"blocked"`
	Boost           float64 `bson:"boost"`
	UpdatedAt       int64   `bson:"updatedAt"`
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
