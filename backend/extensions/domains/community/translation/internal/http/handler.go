// Package httpapi exposes HTTP endpoints for community UGC machine translation
// and administrative cache inspection/purging.
package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/translate"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/locales"
)

const (
	permTranslationManage = "admin.translation.manage"

	maxTargetTypeLen = 32
	maxTargetIDLen   = 128
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// PeerExtractor structurally matches webpolicy.client-peer@1.
type PeerExtractor interface {
	ClientIP(r *http.Request) (netip.Addr, bool)
}

// Handlers binds all HTTP routes owned by domains.translation.
type Handlers struct {
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	Translator    translate.Translator
	RuntimeCfg    runtimecfg.Reader
	Admission     admission.Policy
	Audit         audit.Recorder
	Clock         clock.Source
	PeerExtractor PeerExtractor
}

// Register contributes all 4 HTTP routes owned by domains.translation.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/translate/languages", Handle: http.HandlerFunc(h.listLanguages)},
		{Method: http.MethodPost, Path: "/api/v1/translate", Handle: h.Guard.Optional(h.translateText)},
		{Method: http.MethodGet, Path: "/api/v1/admin/translate/cache/stats", Permission: permTranslationManage, Handle: h.Guard.RequirePermission(permTranslationManage, h.adminCacheStats)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/translate/cache", Permission: permTranslationManage, Handle: h.Guard.RequirePermission(permTranslationManage, h.adminPurgeCache)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "translation"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) listLanguages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=30")
	cfg := h.settings(r.Context())
	h.Responder.OK(w, r, LanguagesResponse{
		Enabled:            cfg.Enabled,
		MaxTextLength:      cfg.MaxTextLength,
		SupportedLanguages: cfg.SupportedLanguageList(),
	})
}

func (h Handlers) translateText(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")

	var subject admission.Subject
	if p != nil && p.AccountID != "" {
		subject = admission.VerifiedUUID(p.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, subject)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.disabled", nil)
		return
	}

	var in TranslateRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	normalized := normalizeText(in.Text)
	if normalized == "" || !utf8.ValidString(normalized) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.invalid_text", nil)
		return
	}
	if utf8.RuneCountInString(normalized) > cfg.MaxTextLength {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.text_too_long", map[string]any{"max": cfg.MaxTextLength})
		return
	}

	targetLang := expression.NormalizeLocale(in.TargetLang)
	if targetLang == "" || !expression.IsCanonicalBCP47(targetLang) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.invalid_language", nil)
		return
	}
	if !cfg.SupportsLanguage(targetLang) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.unsupported_language", nil)
		return
	}

	var sourceLang string
	if rawSrc := strings.TrimSpace(in.SourceLang); rawSrc != "" && !strings.EqualFold(rawSrc, "auto") {
		sourceLang = expression.NormalizeLocale(rawSrc)
		if sourceLang == "" || !expression.IsCanonicalBCP47(sourceLang) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.invalid_language", nil)
			return
		}
	}

	if tt := strings.TrimSpace(in.TargetType); tt != "" && !isValidTargetType(tt) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.invalid_input", nil)
		return
	}
	if tid := strings.TrimSpace(in.TargetID); tid != "" && !isValidTargetID(tid) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.invalid_input", nil)
		return
	}

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.service_unavailable", nil)
		return
	}

	now := h.now()
	dayKey := now.Format("2006-01-02")
	nextDay := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)

	actorKey, dailyLimit := h.quotaActorAndLimit(r, p, cfg)
	quota, err := h.Store.ConsumeDailyQuota(r.Context(), api.QuotaCheck{
		ActorKey:  actorKey,
		DayKey:    dayKey,
		Limit:     dailyLimit,
		Now:       now,
		ExpiresAt: nextDay.Add(24 * time.Hour),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.service_unavailable", nil)
		return
	}
	if !quota.Allowed {
		retryAfterSecs := int(math.Ceil(nextDay.Sub(now).Seconds()))
		if retryAfterSecs < 1 {
			retryAfterSecs = 1
		}
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfterSecs, "translation.quota_exceeded", map[string]any{"limit": dailyLimit})
		return
	}

	textHash := hashNormalizedText(normalized)
	cacheKey := api.CacheKey{
		TextHash:   textHash,
		SourceLang: sourceLang,
		TargetLang: targetLang,
	}
	entry, hit, err := h.Store.GetCached(r.Context(), cacheKey, now)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.service_unavailable", nil)
		return
	}
	if hit {
		h.Responder.OK(w, r, TranslateResponse{
			TranslatedText:     entry.TranslatedText,
			DetectedSourceLang: entry.DetectedSourceLang,
			TargetLang:         entry.TargetLang,
			Provider:           entry.Provider,
			Cached:             true,
		})
		return
	}

	if h.Translator == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.provider_unavailable", nil)
		return
	}
	res, err := h.Translator.Translate(r.Context(), translate.Request{
		Text:       normalized,
		SourceLang: sourceLang,
		TargetLang: targetLang,
	})
	if err != nil || strings.TrimSpace(res.TranslatedText) == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.provider_unavailable", nil)
		return
	}

	detected := expression.NormalizeLocale(res.DetectedSourceLang)
	if detected == "" {
		detected = sourceLang
	}
	providerName := strings.TrimSpace(res.Provider)
	if providerName == "" {
		providerName = "default"
	}

	saved := api.CacheEntry{
		TextHash:           textHash,
		SourceLang:         sourceLang,
		TargetLang:         targetLang,
		TranslatedText:     res.TranslatedText,
		DetectedSourceLang: detected,
		Provider:           providerName,
		CreatedAt:          now,
		ExpiresAt:          now.Add(time.Duration(cfg.CacheTTLSeconds) * time.Second),
	}
	// Cache write failure is non-fatal once the upstream provider returned a valid translation.
	_ = h.Store.PutCached(r.Context(), saved)

	h.Responder.OK(w, r, TranslateResponse{
		TranslatedText:     saved.TranslatedText,
		DetectedSourceLang: saved.DetectedSourceLang,
		TargetLang:         saved.TargetLang,
		Provider:           saved.Provider,
		Cached:             false,
	})
}

func (h Handlers) adminCacheStats(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.service_unavailable", nil)
		return
	}
	stats, err := h.Store.Stats(r.Context(), h.now())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.service_unavailable", nil)
		return
	}
	h.Responder.OK(w, r, CacheStatsResponse{
		TotalEntries:   stats.TotalEntries,
		ActiveEntries:  stats.ActiveEntries,
		ExpiredEntries: stats.ExpiredEntries,
		TotalHits:      stats.TotalHits,
	})
}

func (h Handlers) adminPurgeCache(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")

	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
	switch scope {
	case "", api.PurgeScopeExpired:
		scope = api.PurgeScopeExpired
	case api.PurgeScopeAll:
		scope = api.PurgeScopeAll
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "translation.invalid_input", nil)
		return
	}

	event := audit.Event{
		Action:  audit.Define("translation.cache.purge"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("translation_cache", scope),
		Outcome: audit.Succeeded,
	}

	if h.Store == nil {
		event.Outcome = audit.Failed
		// Audit emission is non-fatal when translation storage is unavailable during purge.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.service_unavailable", nil)
		return
	}

	outcome, err := h.Store.Purge(r.Context(), scope, h.now())
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal when translation cache purge fails in storage.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "translation.service_unavailable", nil)
		return
	}

	// Audit emission is non-fatal after translation cache purge completes cleanly.
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, PurgeCacheResponse{
		Scope:        outcome.Scope,
		DeletedCount: outcome.DeletedCount,
	})
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, params map[string]any) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, params)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "translation.rate_limited", nil)
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) now() time.Time {
	return clock.Now(h.Clock).UTC()
}

func (h Handlers) quotaActorAndLimit(r *http.Request, p *access.Principal, cfg config.Settings) (string, int) {
	if p != nil && p.AccountID != "" {
		return "user:" + p.AccountID, cfg.DailyUserQuota
	}
	peer := h.clientPeerKey(r)
	sum := sha256.Sum256([]byte("translation-guest\x00" + peer))
	return "guest:" + hex.EncodeToString(sum[:]), cfg.DailyGuestQuota
}

func (h Handlers) clientPeerKey(r *http.Request) string {
	if h.PeerExtractor != nil {
		if addr, ok := h.PeerExtractor.ClientIP(r); ok && addr.IsValid() {
			return addr.Unmap().String()
		}
	}
	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(raw); err == nil && host != "" {
		raw = host
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		return addr.Unmap().String()
	}
	return raw
}

func normalizeText(raw string) string {
	replaced := strings.ReplaceAll(raw, "\r\n", "\n")
	replaced = strings.ReplaceAll(replaced, "\r", "\n")
	return strings.TrimSpace(replaced)
}

func hashNormalizedText(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func isValidTargetType(s string) bool {
	if len(s) == 0 || len(s) > maxTargetTypeLen {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

func isValidTargetID(s string) bool {
	if len(s) == 0 || len(s) > maxTargetIDLen || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
