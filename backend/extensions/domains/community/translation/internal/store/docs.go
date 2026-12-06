package store

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
)

type cacheDoc struct {
	TextHash           string    `bson:"textHash"`
	SourceLang         string    `bson:"sourceLang"`
	TargetLang         string    `bson:"targetLang"`
	TranslatedText     string    `bson:"translatedText"`
	DetectedSourceLang string    `bson:"detectedSourceLang"`
	Provider           string    `bson:"provider"`
	Hits               int64     `bson:"hits"`
	CreatedAt          time.Time `bson:"createdAt"`
	UpdatedAt          time.Time `bson:"updatedAt"`
	LastAccessedAt     time.Time `bson:"lastAccessedAt"`
	ExpiresAt          time.Time `bson:"expiresAt"`
}

func (d cacheDoc) toAPI() api.CacheEntry {
	return api.CacheEntry{
		TextHash:           d.TextHash,
		SourceLang:         d.SourceLang,
		TargetLang:         d.TargetLang,
		TranslatedText:     d.TranslatedText,
		DetectedSourceLang: d.DetectedSourceLang,
		Provider:           d.Provider,
		Hits:               d.Hits,
		CreatedAt:          d.CreatedAt,
		ExpiresAt:          d.ExpiresAt,
	}
}

type dailyUsageDoc struct {
	ActorKey  string    `bson:"actorKey"`
	DayKey    string    `bson:"dayKey"`
	Count     int       `bson:"count"`
	CreatedAt time.Time `bson:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt"`
	ExpiresAt time.Time `bson:"expiresAt"`
}

type statsAggDoc struct {
	TotalEntries  int64 `bson:"totalEntries"`
	ActiveEntries int64 `bson:"activeEntries"`
	TotalHits     int64 `bson:"totalHits"`
}
