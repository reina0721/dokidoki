package httpapi

// LanguagesResponse reports public translation availability, limits, and allowed target languages.
type LanguagesResponse struct {
	Enabled            bool     `json:"enabled"`
	MaxTextLength      int      `json:"maxTextLength"`
	SupportedLanguages []string `json:"supportedLanguages"`
}

// TranslateRequest is the JSON payload accepted by POST /api/v1/translate.
type TranslateRequest struct {
	Text       string `json:"text"`
	SourceLang string `json:"sourceLang,omitempty"`
	TargetLang string `json:"targetLang"`
	TargetType string `json:"targetType,omitempty"`
	TargetID   string `json:"targetId,omitempty"`
}

// TranslateResponse is the JSON payload returned by POST /api/v1/translate.
type TranslateResponse struct {
	TranslatedText     string `json:"translatedText"`
	DetectedSourceLang string `json:"detectedSourceLang"`
	TargetLang         string `json:"targetLang"`
	Provider           string `json:"provider"`
	Cached             bool   `json:"cached"`
}

// CacheStatsResponse reports cache occupancy and hit metrics for administrators.
type CacheStatsResponse struct {
	TotalEntries   int64 `json:"totalEntries"`
	ActiveEntries  int64 `json:"activeEntries"`
	ExpiredEntries int64 `json:"expiredEntries"`
	TotalHits      int64 `json:"totalHits"`
}

// PurgeCacheResponse reports the scope and number of entries purged by an admin request.
type PurgeCacheResponse struct {
	Scope        string `json:"scope"`
	DeletedCount int64  `json:"deletedCount"`
}
