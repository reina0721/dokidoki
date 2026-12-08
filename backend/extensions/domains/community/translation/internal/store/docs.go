package store

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
)

type cacheDoc struct {
	TextHash           string    `store:"textHash"`
	SourceLang         string    `store:"sourceLang"`
	TargetLang         string    `store:"targetLang"`
	TranslatedText     string    `store:"translatedText"`
	DetectedSourceLang string    `store:"detectedSourceLang"`
	Provider           string    `store:"provider"`
	Hits               int64     `store:"hits"`
	CreatedAt          time.Time `store:"createdAt"`
	UpdatedAt          time.Time `store:"updatedAt"`
	LastAccessedAt     time.Time `store:"lastAccessedAt"`
	ExpiresAt          time.Time `store:"expiresAt"`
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
	ActorKey  string    `store:"actorKey"`
	DayKey    string    `store:"dayKey"`
	Count     int       `store:"count"`
	CreatedAt time.Time `store:"createdAt"`
	UpdatedAt time.Time `store:"updatedAt"`
	ExpiresAt time.Time `store:"expiresAt"`
}

type statsAggDoc struct {
	TotalEntries int64 `store:"totalEntries"`
	TotalHits    int64 `store:"totalHits"`
}
