package httpapi

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/registry"
)

const (
	permSearchManage = "admin.search.manage"

	maxQueryRunes     = 300
	maxHistoryRunes   = 200
	maxPageSize       = 100
	defaultPageSize   = 20
	maxSuggestLimit   = 50
	defaultSuggestLim = 10
	maxHotLimit       = 100
	defaultHotLimit   = 20
	maxJSONImageBody  = 16 << 20
)

var (
	auditActionSchemaSync     = audit.Define("search.schema.sync")
	auditActionSynonymsUpdate = audit.Define("search.synonyms.update")
	auditActionHotTermsUpdate = audit.Define("search.hot_terms.update")
	auditActionDocUpsert      = audit.Define("search.document.upsert")
	auditActionDocReindex     = audit.Define("search.document.reindex")
	auditActionDocDelete      = audit.Define("search.document.delete")
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// ResolvedVideo structurally matches videos.resolver@1.
type ResolvedVideo = domain.ResolvedVideo

// VideoResolver structurally matches videos.resolver@1.
type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

// ResolvedArticle structurally matches articles.resolver@1.
type ResolvedArticle = domain.ResolvedArticle

// ArticleResolver structurally matches articles.resolver@1.
type ArticleResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedArticle, bool, error)
}

// UserPreferences structurally matches profiles.preferences@1.
type UserPreferences = domain.UserPreferences

// PreferencesReader structurally matches profiles.preferences@1.
type PreferencesReader interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

// RecentSearchPreferencesReader is an optional extension interface that profiles.preferences@1
// providers or test doubles may implement to expose the user's noRecentSearch opt-out.
type RecentSearchPreferencesReader interface {
	NoRecentSearch(ctx context.Context, accountID string) (bool, error)
}

// Handlers binds all HTTP routes owned by domains.search.
type Handlers struct {
	Store       api.Store
	Indexer     api.Indexer
	Sources     *registry.Registry
	IndexClient search.IndexClient
	Embedder    search.Embedder
	Videos      VideoResolver
	Articles    ArticleResolver
	RuntimeCfg  runtimecfg.Reader
	HotCache    hotcache.Factory
	Preferences PreferencesReader
	Jobs        jobs.Enqueuer
	Guard       Guard
	Responder   transport.Responder
	Audit       audit.Recorder
	Admission   admission.Policy
	Clock       clock.Source

	hotBoardCache hotcache.Namespace
	suggestCache  hotcache.Namespace
}

// Register initializes bounded L1 caches and contributes all 15 HTTP routes owned by domains.search.
func (h Handlers) Register(routes transport.Routes) error {
	if h.HotCache != nil {
		if ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       "search-hot-board",
			MaxEntries: 16,
			DefaultTTL: 60 * time.Second,
		}); err == nil {
			h.hotBoardCache = ns
		}
		if ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       "search-suggest",
			MaxEntries: 1024,
			DefaultTTL: 30 * time.Second,
		}); err == nil {
			h.suggestCache = ns
		}
	}

	for _, rt := range []transport.Route{
		// 1. Federated Search & Autocomplete / Spell-Check
		{Method: http.MethodGet, Path: "/api/v1/search", Handle: h.Guard.Optional(h.federatedSearch)},
		{Method: http.MethodGet, Path: "/api/v1/search/suggest", Handle: h.Guard.Optional(h.suggest)},

		// 2. Real-Time Hot Search Board
		{Method: http.MethodGet, Path: "/api/v1/search/hot", Handle: h.Guard.Optional(h.getHotBoard)},

		// 3. Hybrid Semantic Vector Search & Perceptual-Hash Reverse Image Search
		{Method: http.MethodPost, Path: "/api/v1/search/semantic", Handle: h.Guard.Optional(h.semanticSearch)},
		{Method: http.MethodPost, Path: "/api/v1/search/by-image", Handle: h.Guard.Optional(h.searchByImage)},

		// 4. Cloud Recent Search History Sync
		{Method: http.MethodGet, Path: "/api/v1/me/search-history", Handle: h.Guard.RequireSession(h.listSearchHistory)},
		{Method: http.MethodPost, Path: "/api/v1/me/search-history", Handle: h.Guard.RequireSession(h.recordSearchHistory)},
		{Method: http.MethodDelete, Path: "/api/v1/me/search-history", Handle: h.Guard.RequireSession(h.clearSearchHistory)},
		{Method: http.MethodDelete, Path: "/api/v1/me/search-history/{termId}", Handle: h.Guard.RequireSession(h.deleteSearchHistoryItem)},

		// 5. Admin Search Schema, Telemetry, Synonyms, Hot-Board Curation & Document Management
		{Method: http.MethodGet, Path: "/api/v1/admin/search/stats", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminGetStats)},
		{Method: http.MethodPost, Path: "/api/v1/admin/search/schema/sync", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminSyncSchema)},
		{Method: http.MethodGet, Path: "/api/v1/admin/search/synonyms", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminListSynonyms)},
		{Method: http.MethodPut, Path: "/api/v1/admin/search/synonyms", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminUpdateSynonyms)},
		{Method: http.MethodGet, Path: "/api/v1/admin/search/hot-terms", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminListHotTerms)},
		{Method: http.MethodPut, Path: "/api/v1/admin/search/hot-terms", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminUpdateHotTerms)},
		{Method: http.MethodGet, Path: "/api/v1/admin/search/documents", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminListDocuments)},
		{Method: http.MethodPost, Path: "/api/v1/admin/search/documents/upsert", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminUpsertDocument)},
		{Method: http.MethodPost, Path: "/api/v1/admin/search/documents/{kind}/{id}/reindex", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminReindexDocument)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/search/documents/{kind}/{id}", Permission: permSearchManage, Handle: h.Guard.RequirePermission(permSearchManage, h.adminDeleteDocument)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "search"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UTC().UnixMilli()
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "search.rate_limited", nil)
}

func (h Handlers) admitInteraction(w http.ResponseWriter, r *http.Request, accountID string) (func(), bool) {
	release, allowed, retryAfter := admission.BeginWithRetry(
		r.Context(),
		h.Admission,
		admission.Interaction,
		admission.VerifiedUUID(accountID),
	)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return nil, false
	}
	return release, true
}

func (h Handlers) isRecentSearchOptedOut(ctx context.Context, accountID string) bool {
	if accountID == "" || h.Preferences == nil {
		return false
	}
	// Touch base profiles.preferences@1 contract for preference availability.
	_, _, _ = h.Preferences.PreferencesByAccountID(ctx, accountID)
	if ext, ok := h.Preferences.(RecentSearchPreferencesReader); ok {
		optedOut, err := ext.NoRecentSearch(ctx, accountID)
		if err == nil && optedOut {
			return true
		}
	}
	return false
}

func (h Handlers) purgeHotBoardCache() {
	if h.hotBoardCache != nil {
		h.hotBoardCache.Purge()
	}
}

func (h Handlers) purgeSuggestCache() {
	if h.suggestCache != nil {
		h.suggestCache.Purge()
	}
}

func parseKindsParam(raw string) ([]string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, api.KindAll) {
		return nil, true
	}
	parts := strings.Split(trimmed, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		norm, ok := api.NormalizeKind(p)
		if !ok {
			return nil, false
		}
		if norm == api.KindAll {
			return nil, true
		}
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out, true
}

func parseKindsSlice(raw []string) ([]string, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		norm, ok := api.NormalizeKind(item)
		if !ok {
			return nil, false
		}
		if norm == api.KindAll {
			return nil, true
		}
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out, true
}

func parseTimestampParam(raw string) (*int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	if ms, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if ms < 0 {
			return nil, false
		}
		return &ms, true
	}
	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		ms := ts.UTC().UnixMilli()
		return &ms, true
	}
	if ts, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		ms := ts.UTC().UnixMilli()
		return &ms, true
	}
	return nil, false
}

func parseOptionalBoolParam(raw string) (*bool, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return nil, true
	}
	switch trimmed {
	case "true", "1":
		v := true
		return &v, true
	case "false", "0":
		v := false
		return &v, true
	default:
		return nil, false
	}
}

func parseOptionalFloatParam(raw string) (*float64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || v < 0 {
		return nil, false
	}
	return &v, true
}

func parseLimitParam(raw string, def, maxVal int) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, true
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 1 || n > maxVal {
		return 0, false
	}
	return n, true
}

func decodeBoundedJSON(r *http.Request, maxBytes int64, dst any) bool {
	if r.Body == nil {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > maxBytes {
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := dec.Decode(dst); err != nil {
		return false
	}
	return true
}

func clientPeerAddr(r *http.Request) string {
	if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); fwd != "" {
		if first, _, ok := strings.Cut(fwd, ","); ok {
			if trimmed := strings.TrimSpace(first); trimmed != "" {
				return trimmed
			}
		}
		return fwd
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	return r.RemoteAddr
}
