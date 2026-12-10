// Package httpapi implements the HTTP transport handlers for domains.articles.
package httpapi

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
)

const (
	maxTitleRunes           = 200
	maxSummaryRunes         = 500
	maxChangeSummaryRune    = 300
	maxTagsCount            = 16
	maxTagRunes             = 40
	maxTagIDsCount          = 20
	maxRequiredTierIDLen    = 128
	maxDisclosureLabelRunes = 120
	maxSearchQueryRunes     = 100
	defaultImageMaxBytes = 10 * 1024 * 1024
	hardImageMaxBytes    = 20 * 1024 * 1024
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool)
}

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.
type InteractionPrivacy = struct {
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

// InteractionPrivacyReader structurally matches profiles.interaction-privacy@1.
type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

// Following structurally matches relationships.following@1.
type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.
type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

// PurposeUploadSigner structurally matches assets.purpose-upload@1.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// EmbedLookup structurally matches content.embed-lookup@1.
type EmbedLookup interface {
	BatchResolveEmbeds(ctx context.Context, viewerAccountID string, refs []content.EmbedRef) (map[string]content.EmbedCard, error)
}

// BlockRuleSet structurally matches blocking.content-policy@1.0.0.
type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

// ContentPolicy structurally matches blocking.content-policy@1.0.0.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// WorkDisclosure structurally matches promotions.disclosures@1.0.0.
type WorkDisclosure = struct {
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	BrandDealID                 string
	BrandName                   string
	Locked                      bool
}

// DisclosureReader structurally matches promotions.disclosures@1.0.0.
type DisclosureReader interface {
	BatchWorkDisclosures(ctx context.Context, keys []string) (map[string]WorkDisclosure, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0.
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// TagResolver structurally matches tags.resolve@1.0.0.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// Handlers binds all HTTP routes owned by domains.articles.
type Handlers struct {
	Store         api.Store
	Richtext      *richtext.Processor
	Guard         Guard
	Responder     transport.Responder
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Privacy       InteractionPrivacyReader
	Following     Following
	Blocking      BlockingRelations
	ContentPolicy ContentPolicy
	Entitlements  entitlement.Evaluator
	Tags          TagResolver
	Disclosures   DisclosureReader
	PurposeUpload PurposeUploadSigner
	EmbedLookup   EmbedLookup
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func (h Handlers) processor() *richtext.Processor {
	if h.Richtext != nil {
		return h.Richtext
	}
	return richtext.New()
}

// Register contributes all HTTP endpoints owned by domains.articles.
func (h Handlers) Register(routes transport.Routes) error {
	if h.Richtext == nil {
		h.Richtext = richtext.New()
	}
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/articles", Handle: h.Guard.Optional(h.listArticles)},
		{Method: http.MethodPost, Path: "/api/v1/articles", Handle: h.Guard.RequireActiveSession(h.createArticle)},
		{Method: http.MethodGet, Path: "/api/v1/me/articles", Handle: h.Guard.RequireSession(h.listMyArticles)},
		{Method: http.MethodPost, Path: "/api/v1/articles/image-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createImageUploadSession)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}", Handle: h.Guard.Optional(h.getArticle)},
		{Method: http.MethodPatch, Path: "/api/v1/articles/{articleId}", Handle: h.Guard.RequireActiveSession(h.updateArticle)},
		{Method: http.MethodDelete, Path: "/api/v1/articles/{articleId}", Handle: h.Guard.RequireSession(h.deleteArticle)},

		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/revisions", Handle: h.Guard.Optional(h.listRevisions)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/revisions/{revision}", Handle: h.Guard.Optional(h.getRevision)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/revisions/{fromRev}/diff/{toRev}", Handle: h.Guard.Optional(h.diffRevisions)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/errata", Handle: h.Guard.RequireActiveSession(h.createErrata)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/errata", Handle: h.Guard.Optional(h.listErrata)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/errata/{errataId}/accept", Handle: h.Guard.RequireActiveSession(h.acceptErrata)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/errata/{errataId}/reject", Handle: h.Guard.RequireActiveSession(h.rejectErrata)},

		{Method: http.MethodPost, Path: "/api/v1/anthologies", Handle: h.Guard.RequireActiveSession(h.createAnthology)},
		{Method: http.MethodGet, Path: "/api/v1/anthologies", Handle: h.Guard.Optional(h.listAnthologies)},
		{Method: http.MethodGet, Path: "/api/v1/anthologies/{anthologyId}", Handle: h.Guard.Optional(h.getAnthology)},
		{Method: http.MethodPatch, Path: "/api/v1/anthologies/{anthologyId}", Handle: h.Guard.RequireActiveSession(h.updateAnthology)},
		{Method: http.MethodDelete, Path: "/api/v1/anthologies/{anthologyId}", Handle: h.Guard.RequireSession(h.deleteAnthology)},
		{Method: http.MethodPut, Path: "/api/v1/anthologies/{anthologyId}/articles", Handle: h.Guard.RequireActiveSession(h.setAnthologyArticles)},
		{Method: http.MethodPut, Path: "/api/v1/anthologies/{anthologyId}/subscription", Handle: h.Guard.RequireActiveSession(h.subscribeAnthology)},
		{Method: http.MethodDelete, Path: "/api/v1/anthologies/{anthologyId}/subscription", Handle: h.Guard.RequireActiveSession(h.unsubscribeAnthology)},
		{Method: http.MethodGet, Path: "/api/v1/me/anthology-subscriptions", Handle: h.Guard.RequireSession(h.listMyAnthologySubscriptions)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/anthologies", Handle: h.Guard.Optional(h.listUserAnthologies)},

		{Method: http.MethodGet, Path: "/api/v1/admin/articles/pending", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminListPending)},
		{Method: http.MethodGet, Path: "/api/v1/admin/articles/pending/{articleId}", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminGetPending)},
		{Method: http.MethodPost, Path: "/api/v1/admin/articles/{articleId}/approve", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminApprove)},
		{Method: http.MethodPost, Path: "/api/v1/admin/articles/{articleId}/reject", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminReject)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/articles/{articleId}", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminDelete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "articles"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "articles.rate_limited", nil)
}

func (h Handlers) resolveIPRegion(r *http.Request) *api.IPRegion {
	if h.PeerExtractor == nil || h.GeoIP == nil {
		return nil
	}
	addr, ok := h.PeerExtractor.ClientIP(r)
	if !ok {
		return nil
	}
	loc, found, err := h.GeoIP.LookupIP(r.Context(), addr, transport.AcceptedLocales(r.Context()))
	if err != nil || !found {
		return nil
	}
	region := loc.DisplayRegion()
	if loc.CountryCode == "" && region == "" {
		return nil
	}
	return &api.IPRegion{
		CountryCode: loc.CountryCode,
		RegionName:  region,
	}
}

func (h Handlers) fetchProfileMap(ctx context.Context, accountIDs []string) map[string]ProfileCard {
	if h.Profiles == nil || len(accountIDs) == 0 {
		return nil
	}
	unique := make([]string, 0, len(accountIDs))
	for _, id := range accountIDs {
		if id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil
	}
	cards, err := h.Profiles.BatchByAccountIDs(ctx, unique)
	if err != nil {
		return nil
	}
	return cards
}

func (h Handlers) fetchDisclosures(ctx context.Context, articleIDs []string) map[string]WorkDisclosure {
	if h.Disclosures == nil || len(articleIDs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(articleIDs))
	seen := make(map[string]struct{}, len(articleIDs))
	for _, id := range articleIDs {
		if id == "" {
			continue
		}
		k := "article:" + id
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return nil
	}
	out, err := h.Disclosures.BatchWorkDisclosures(ctx, keys)
	if err != nil {
		return nil
	}
	return out
}

func (h Handlers) resolveContentBlockPolicy(ctx context.Context, viewer *access.Principal) ([]string, []int64, func(string) bool) {
	if h.ContentPolicy == nil || viewer == nil || viewer.AccountID == "" {
		return nil, nil, nil
	}
	rules, err := h.ContentPolicy.ForAccount(ctx, viewer.AccountID)
	if err != nil {
		return nil, nil, nil
	}
	var excludedAuthors []string
	seenAuthors := make(map[string]struct{}, len(rules.Authors))
	for _, a := range rules.Authors {
		if a != nil && *a != "" {
			if _, dup := seenAuthors[*a]; !dup {
				seenAuthors[*a] = struct{}{}
				excludedAuthors = append(excludedAuthors, *a)
			}
		}
	}
	var excludedTags []int64
	if len(rules.Tags) > 0 {
		rawTags := make([]int64, 0, len(rules.Tags))
		seenTags := make(map[int64]struct{}, len(rules.Tags))
		for _, t := range rules.Tags {
			if !math.IsNaN(t) && !math.IsInf(t, 0) && t > 0 && t == math.Trunc(t) {
				tid := int64(t)
				if _, dup := seenTags[tid]; !dup {
					seenTags[tid] = struct{}{}
					rawTags = append(rawTags, tid)
				}
			}
		}
		if len(rawTags) > 0 {
			if h.Tags != nil {
				if expanded, expErr := h.Tags.ExpandQueryIDs(ctx, rawTags, false); expErr == nil && len(expanded) > 0 {
					rawTags = expanded
				}
			}
			excludedTags = rawTags
		}
	}
	textMatch, _ := h.ContentPolicy.TextFilter(ctx, viewer.AccountID)
	return excludedAuthors, excludedTags, textMatch
}

func (h Handlers) normalizeTagIDs(ctx context.Context, raw []int64) ([]int64, bool) {
	if len(raw) > maxTagIDsCount {
		return nil, false
	}
	if len(raw) == 0 {
		return []int64{}, true
	}
	seen := make(map[int64]struct{}, len(raw))
	clean := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			return nil, false
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if h.Tags != nil && len(clean) > 0 {
		if canon, err := h.Tags.CanonicalizeIDs(ctx, clean); err == nil {
			dedup := make([]int64, 0, len(canon))
			seenCanon := make(map[int64]struct{}, len(canon))
			for _, id := range canon {
				if id <= 0 {
					continue
				}
				if _, dup := seenCanon[id]; dup {
					continue
				}
				seenCanon[id] = struct{}{}
				dedup = append(dedup, id)
			}
			return dedup, true
		}
	}
	return clean, true
}

func (h Handlers) verifyEmbeds(ctx context.Context, authorAccountID, selfArticleID string, refs []api.EmbedRef) (int, string, []transport.FieldError) {
	if len(refs) == 0 {
		return 0, "", nil
	}
	contentRefs := make([]content.EmbedRef, 0, len(refs))
	for _, ref := range refs {
		if selfArticleID != "" && ref.Kind == "article" && ref.ID == selfArticleID {
			return http.StatusUnprocessableEntity, "articles.invalid_embed", []transport.FieldError{{
				Field:   "embeddedRefs",
				Code:    "articles.invalid_embed",
				Message: "article cannot embed itself",
			}}
		}
		contentRefs = append(contentRefs, content.EmbedRef{Kind: ref.Kind, ID: ref.ID})
	}
	if h.EmbedLookup == nil {
		return 0, "", nil
	}
	cards, err := h.EmbedLookup.BatchResolveEmbeds(ctx, authorAccountID, contentRefs)
	if err != nil {
		return http.StatusServiceUnavailable, "articles.service_unavailable", nil
	}
	var invalid []transport.FieldError
	for _, ref := range refs {
		key := ref.Kind + ":" + ref.ID
		card, ok := cards[key]
		if !ok || !card.Available {
			invalid = append(invalid, transport.FieldError{
				Field:   "embeddedRefs",
				Code:    "articles.invalid_embed",
				Message: key,
			})
		}
	}
	if len(invalid) > 0 {
		return http.StatusUnprocessableEntity, "articles.invalid_embed", invalid
	}
	return 0, "", nil
}

func (h Handlers) hydrateEmbeds(ctx context.Context, viewerAccountID string, refs []api.EmbedRef) []EmbeddedCardDTO {
	if len(refs) == 0 {
		return []EmbeddedCardDTO{}
	}
	contentRefs := make([]content.EmbedRef, 0, len(refs))
	for _, ref := range refs {
		contentRefs = append(contentRefs, content.EmbedRef{Kind: ref.Kind, ID: ref.ID})
	}
	var cards map[string]content.EmbedCard
	if h.EmbedLookup != nil {
		if resolved, err := h.EmbedLookup.BatchResolveEmbeds(ctx, viewerAccountID, contentRefs); err == nil {
			cards = resolved
		}
	}
	out := make([]EmbeddedCardDTO, 0, len(refs))
	for _, ref := range refs {
		key := ref.Kind + ":" + ref.ID
		if card, ok := cards[key]; ok {
			out = append(out, toEmbeddedCardDTO(card))
		} else {
			out = append(out, EmbeddedCardDTO{
				Kind:      ref.Kind,
				ID:        ref.ID,
				Available: false,
				Reason:    "unavailable",
			})
		}
	}
	return out
}

// checkArticleReadable verifies lifecycle status, visibility, following, blocking, and compliance.
// Returns true if readable; otherwise writes the exact error response.
func (h Handlers) checkArticleReadable(w http.ResponseWriter, r *http.Request, viewer *access.Principal, art api.Article) bool {
	var viewerAccountID string
	if viewer != nil {
		viewerAccountID = viewer.AccountID
	}
	isAuthor := viewerAccountID != "" && viewerAccountID == art.AuthorAccountID

	if !isAuthor {
		if art.Status != api.StatusPublished || art.Visibility == api.VisibilityPrivate {
			h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
			return false
		}
		if h.Blocking != nil && viewerAccountID != "" {
			blocked, byOther, _, err := h.Blocking.BlockRelations(r.Context(), viewerAccountID, art.AuthorAccountID, art.AuthorUID)
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
				return false
			}
			if blocked || byOther {
				h.writeErr(w, r, http.StatusForbidden, "articles.user_blocked")
				return false
			}
		}
		if art.Visibility == api.VisibilityFollowersOnly {
			if viewerAccountID == "" || h.Following == nil {
				h.writeErr(w, r, http.StatusForbidden, "articles.followers_only")
				return false
			}
			following, err := h.Following.IsFollowing(r.Context(), viewerAccountID, art.AuthorAccountID)
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
				return false
			}
			if !following {
				h.writeErr(w, r, http.StatusForbidden, "articles.followers_only")
				return false
			}
		}
		if art.Visibility == api.VisibilitySponsorsOnly || art.Visibility == api.VisibilityVIPOnly || art.Visibility == api.VisibilityPaid {
			if !art.IsTrialPreview {
				if viewerAccountID == "" || h.Entitlements == nil {
					h.writeErr(w, r, http.StatusForbidden, "articles.entitlement_required")
					return false
				}
				dec, err := h.Entitlements.CheckWorkAccess(r.Context(), entitlement.WorkAccessRequest{
					ViewerAccountID:  viewerAccountID,
					CreatorAccountID: art.AuthorAccountID,
					WorkKind:         "article",
					WorkID:           art.ArticleID,
					RequiredGate:     art.Visibility,
					RequiredTierID:   art.RequiredTierID,
					IsTrialPreview:   art.IsTrialPreview,
				})
				if err != nil {
					h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
					return false
				}
				if !dec.Allowed {
					h.writeErr(w, r, http.StatusForbidden, "articles.entitlement_required")
					return false
				}
			}
		}
		if h.Guard != nil {
			if _, ok := h.Guard.CheckCompliance(w, r, viewer, art.AgeRating, art.YouthPoolApproved); !ok {
				return false
			}
		}
	}
	return true
}

func (h Handlers) writeRichtextError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, richtext.ErrInvalidFormat):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_format")
	case errors.Is(err, richtext.ErrInvalidEmbed):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_embed")
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_content")
	}
}

func (h Handlers) listArticles(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var sub admission.Subject
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var youthOnly bool
	if h.Guard != nil {
		decision, ok := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
		if !ok {
			return
		}
		youthOnly = decision.YouthOnly
	}

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, []string{"createdAt", "viewCount", "updatedAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}

	var authorUID int64
	if rawUID := strings.TrimSpace(q.Get("authorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_uid")
			return
		}
		authorUID = uid
	}

	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	tag := strings.TrimSpace(q.Get("tag"))
	if utf8.RuneCountInString(tag) > maxTagRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	excludedAuthors, excludedTagIDs, textMatch := h.resolveContentBlockPolicy(r.Context(), viewer)

	rows, total, err := h.Store.ListPublicArticles(r.Context(), api.ListArticlesQuery{
		AuthorUID:       authorUID,
		Tag:             tag,
		Query:           search,
		YouthOnly:       youthOnly,
		ExcludedAuthors: excludedAuthors,
		ExcludedTagIDs:  excludedTagIDs,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
		SortBy:          pg.SortBy,
		SortOrder:       pg.SortOrder,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	if len(excludedAuthors) > 0 || len(excludedTagIDs) > 0 || textMatch != nil {
		filtered := make([]api.Article, 0, len(rows))
		for _, row := range rows {
			if len(excludedAuthors) > 0 && slices.Contains(excludedAuthors, row.AuthorAccountID) {
				continue
			}
			if len(excludedTagIDs) > 0 && slices.ContainsFunc(row.TagIDs, func(id int64) bool { return slices.Contains(excludedTagIDs, id) }) {
				continue
			}
			if textMatch != nil && (textMatch(row.Title) || textMatch(row.Summary)) {
				continue
			}
			filtered = append(filtered, row)
		}
		rows = filtered
	}

	authorIDs := make([]string, 0, len(rows))
	articleIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorAccountID)
		articleIDs = append(articleIDs, row.ArticleID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	disclosures := h.fetchDisclosures(r.Context(), articleIDs)

	items := make([]ArticleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		card, ok := cards[row.AuthorAccountID]
		items = append(items, toArticleSummary(row, toAuthorCard(card, ok), disclosures["article:"+row.ArticleID]))
	}

	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) listMyArticles(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && !validStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_status")
		return
	}

	rows, total, err := h.Store.ListAuthorArticles(r.Context(), p.AccountID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	articleIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		articleIDs = append(articleIDs, row.ArticleID)
	}
	cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
	disclosures := h.fetchDisclosures(r.Context(), articleIDs)
	card, hasCard := cards[p.AccountID]
	authorDTO := toAuthorCard(card, hasCard)

	items := make([]ArticleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toArticleSummary(row, authorDTO, disclosures["article:"+row.ArticleID]))
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) createArticle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in CreateArticleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	title := strings.TrimSpace(in.Title)
	summary := strings.TrimSpace(in.Summary)
	cover := strings.TrimSpace(in.Cover)
	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes || utf8.RuneCountInString(summary) > maxSummaryRunes || utf8.RuneCountInString(changeSummary) > maxChangeSummaryRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	visibility := strings.ToLower(strings.TrimSpace(in.Visibility))
	if visibility == "" {
		visibility = api.VisibilityPublic
	}
	if !validVisibility(visibility) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
		return
	}

	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = api.StatusPublished
	}
	if status != api.StatusDraft && status != api.StatusPending && status != api.StatusPublished {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_status")
		return
	}

	ageRating := strings.ToLower(strings.TrimSpace(in.AgeRating))
	if ageRating == "" {
		ageRating = access.RatingAll
	}
	if !validAgeRating(ageRating) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	policy := api.CommentPolicy{Mode: api.CommentPolicyOpen}
	if in.CommentPolicy != nil {
		cp := fromCommentPolicyDTO(*in.CommentPolicy)
		if !validCommentPolicy(cp) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		policy = cp
	}

	tags, ok := normalizeTags(in.Tags)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	tagIDs, tagIDsOK := h.normalizeTagIDs(r.Context(), in.TagIDs)
	if !tagIDsOK {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	requiredTierID := strings.TrimSpace(in.RequiredTierID)
	disclosureLabel := strings.TrimSpace(in.DisclosureLabel)
	if len(requiredTierID) > maxRequiredTierIDLen || utf8.RuneCountInString(disclosureLabel) > maxDisclosureLabelRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	processed, err := h.processor().Process(richtext.Input{
		Format:       in.Format,
		Markdown:     in.Markdown,
		ASTBlocks:    fromASTBlockDTOs(in.ASTBlocks),
		EmbeddedRefs: fromEmbedRefDTOs(in.EmbeddedRefs),
	})
	if err != nil {
		h.writeRichtextError(w, r, err)
		return
	}

	if errStatus, errCode, details := h.verifyEmbeds(r.Context(), p.AccountID, "", processed.EmbeddedRefs); errCode != "" {
		h.writeErr(w, r, errStatus, errCode, details...)
		return
	}

	saved, err := h.Store.CreateArticle(r.Context(), api.CreateArticleInput{
		AuthorAccountID:             p.AccountID,
		AuthorUID:                   p.UID,
		Title:                       title,
		Summary:                     summary,
		Cover:                       cover,
		Format:                      processed.Format,
		Markdown:                    processed.Markdown,
		ASTBlocks:                   processed.ASTBlocks,
		SanitizedHTML:               processed.SanitizedHTML,
		WordCount:                   processed.WordCount,
		ReadingTimeSeconds:          processed.ReadingTimeSeconds,
		TOC:                         processed.TOC,
		Paragraphs:                  processed.Paragraphs,
		EmbeddedRefs:                processed.EmbeddedRefs,
		ImageKeys:                   processed.ImageKeys,
		Tags:                        tags,
		TagIDs:                      tagIDs,
		Visibility:                  visibility,
		RequiredTierID:              requiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             disclosureLabel,
		Status:                      status,
		AgeRating:                   ageRating,
		CommentPolicy:               policy,
		IPRegion:                    h.resolveIPRegion(r),
		ChangeSummary:               changeSummary,
		Now:                         clock.Now(h.Clock).UnixMilli(),
	})
	if errors.Is(err, api.ErrAssetOwnershipMismatch) {
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
	disclosures := h.fetchDisclosures(r.Context(), []string{saved.ArticleID})
	card, hasCard := cards[p.AccountID]
	embeds := h.hydrateEmbeds(r.Context(), p.AccountID, saved.EmbeddedRefs)
	h.Responder.Created(w, r, toArticleDetail(saved, toAuthorCard(card, hasCard), embeds, disclosures["article:"+saved.ArticleID]))
}

func (h Handlers) getArticle(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	if articleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}

	art, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	if !h.checkArticleReadable(w, r, viewer, art) {
		return
	}

	if h.Privacy != nil {
		priv, pErr := h.Privacy.InteractionPrivacy(r.Context(), art.AuthorAccountID)
		if pErr == nil {
			transport.ApplyIndexingHeaders(w.Header(), priv.DisallowSearchIndexing, priv.DisallowAICrawling)
		}
	}

	var viewerAccountID string
	if viewer != nil {
		viewerAccountID = viewer.AccountID
	}
	h.writeArticleDetail(w, r, art, viewerAccountID)
}

func (h Handlers) writeArticleDetail(w http.ResponseWriter, r *http.Request, art api.Article, viewerAccountID string) {
	cards := h.fetchProfileMap(r.Context(), []string{art.AuthorAccountID})
	disclosures := h.fetchDisclosures(r.Context(), []string{art.ArticleID})
	card, hasCard := cards[art.AuthorAccountID]
	embeds := h.hydrateEmbeds(r.Context(), viewerAccountID, art.EmbeddedRefs)

	h.Responder.OK(w, r, toArticleDetail(art, toAuthorCard(card, hasCard), embeds, disclosures["article:"+art.ArticleID]))
}

func (h Handlers) updateArticle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	articleID := strings.TrimSpace(r.PathValue("articleId"))
	if articleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}

	var in UpdateArticleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	cur, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if cur.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
		return
	}

	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if utf8.RuneCountInString(changeSummary) > maxChangeSummaryRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	upd := api.UpdateArticleInput{
		ArticleID:      articleID,
		ActorAccountID: p.AccountID,
		ChangeSummary:  changeSummary,
		IPRegion:       h.resolveIPRegion(r),
		Now:            clock.Now(h.Clock).UnixMilli(),
	}

	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Title = &t
	}
	if in.Summary != nil {
		s := strings.TrimSpace(*in.Summary)
		if utf8.RuneCountInString(s) > maxSummaryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Summary = &s
	}
	if in.Cover != nil {
		c := strings.TrimSpace(*in.Cover)
		upd.Cover = &c
	}
	if in.Tags != nil {
		tags, ok := normalizeTags(*in.Tags)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Tags = tags
		upd.TagsSet = true
	}
	if in.TagIDs != nil {
		tagIDs, ok := h.normalizeTagIDs(r.Context(), *in.TagIDs)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.TagIDs = tagIDs
		upd.TagIDsSet = true
	}
	if in.Visibility != nil {
		v := strings.ToLower(strings.TrimSpace(*in.Visibility))
		if !validVisibility(v) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
			return
		}
		upd.Visibility = &v
	}
	if in.RequiredTierID != nil {
		tid := strings.TrimSpace(*in.RequiredTierID)
		if len(tid) > maxRequiredTierIDLen {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.RequiredTierID = &tid
	}
	if in.IsTrialPreview != nil {
		upd.IsTrialPreview = in.IsTrialPreview
	}
	if in.ContainsCommercialPromotion != nil {
		upd.ContainsCommercialPromotion = in.ContainsCommercialPromotion
	}
	if in.DisclosureLabel != nil {
		lbl := strings.TrimSpace(*in.DisclosureLabel)
		if utf8.RuneCountInString(lbl) > maxDisclosureLabelRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.DisclosureLabel = &lbl
	}
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		if st != api.StatusDraft && st != api.StatusPending && st != api.StatusPublished && st != api.StatusArchived {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_status")
			return
		}
		upd.Status = &st
	}
	if in.AgeRating != nil {
		ar := strings.ToLower(strings.TrimSpace(*in.AgeRating))
		if !validAgeRating(ar) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.AgeRating = &ar
	}
	if in.CommentPolicy != nil {
		cp := fromCommentPolicyDTO(*in.CommentPolicy)
		if !validCommentPolicy(cp) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.CommentPolicy = &cp
	}

	if in.Format != nil || in.Markdown != nil || in.ASTBlocks != nil || in.EmbeddedRefs != nil {
		fmtVal := cur.Format
		if in.Format != nil {
			fmtVal = *in.Format
		}
		mdVal := cur.Markdown
		if in.Markdown != nil {
			mdVal = *in.Markdown
		}
		astVal := cur.ASTBlocks
		if in.ASTBlocks != nil {
			astVal = fromASTBlockDTOs(*in.ASTBlocks)
		}
		var explicitEmbeds []api.EmbedRef
		if in.EmbeddedRefs != nil {
			explicitEmbeds = fromEmbedRefDTOs(*in.EmbeddedRefs)
		}

		processed, procErr := h.processor().Process(richtext.Input{
			Format:       fmtVal,
			Markdown:     mdVal,
			ASTBlocks:    astVal,
			EmbeddedRefs: explicitEmbeds,
		})
		if procErr != nil {
			h.writeRichtextError(w, r, procErr)
			return
		}
		if errStatus, errCode, details := h.verifyEmbeds(r.Context(), p.AccountID, articleID, processed.EmbeddedRefs); errCode != "" {
			h.writeErr(w, r, errStatus, errCode, details...)
			return
		}
		upd.ContentUpdated = true
		upd.Format = &processed.Format
		upd.Markdown = &processed.Markdown
		upd.ASTBlocks = processed.ASTBlocks
		upd.ASTBlocksSet = true
		upd.SanitizedHTML = &processed.SanitizedHTML
		upd.WordCount = &processed.WordCount
		upd.ReadingTimeSeconds = &processed.ReadingTimeSeconds
		upd.TOC = processed.TOC
		upd.Paragraphs = processed.Paragraphs
		upd.EmbeddedRefs = processed.EmbeddedRefs
		upd.ImageKeys = processed.ImageKeys
	}

	saved, err := h.Store.UpdateArticle(r.Context(), upd)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
		return
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
	disclosures := h.fetchDisclosures(r.Context(), []string{saved.ArticleID})
	card, hasCard := cards[p.AccountID]
	embeds := h.hydrateEmbeds(r.Context(), p.AccountID, saved.EmbeddedRefs)
	h.Responder.OK(w, r, toArticleDetail(saved, toAuthorCard(card, hasCard), embeds, disclosures["article:"+saved.ArticleID]))
}

func (h Handlers) deleteArticle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	if articleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	err := h.Store.DeleteArticle(r.Context(), articleID, p.AccountID, false, clock.Now(h.Clock).UnixMilli())
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func (h Handlers) createImageUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in ImageUploadSessionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	purpose := strings.ToLower(strings.TrimSpace(in.Purpose))
	if purpose != api.PurposeArticleCover && purpose != api.PurposeArticleImage {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_purpose")
		return
	}
	contentType := strings.TrimSpace(in.ContentType)
	if contentType == "" {
		contentType = "image/*"
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	maxBytes := in.MaxBytes
	if maxBytes == 0 {
		maxBytes = defaultImageMaxBytes
	}
	if maxBytes < 0 || maxBytes > hardImageMaxBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "articles.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, purpose, contentType, maxBytes)
	if err != nil || grant.AssetKey == "" || grant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, ImageUploadGrantDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
		Purpose:   purpose,
	})
}

func decodeOptionalBody(h Handlers, w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		if r.Body != nil {
			// Drain empty body cleanly before handler execution.
			_, _ = io.Copy(io.Discard, r.Body)
		}
		return true
	}
	return h.Responder.Decode(w, r, dst)
}

func validVisibility(v string) bool {
	switch v {
	case api.VisibilityPublic, api.VisibilityFollowersOnly, api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid, api.VisibilityUnlisted, api.VisibilityPrivate:
		return true
	default:
		return false
	}
}

func validStatus(s string) bool {
	switch s {
	case api.StatusDraft, api.StatusPending, api.StatusPublished, api.StatusRejected, api.StatusArchived:
		return true
	default:
		return false
	}
}

func validAgeRating(r string) bool {
	switch r {
	case access.RatingAll, access.RatingTeen, access.RatingMature, access.RatingAdult:
		return true
	default:
		return false
	}
}

func validCommentPolicy(p api.CommentPolicy) bool {
	switch p.Mode {
	case api.CommentPolicyOpen, api.CommentPolicyFollowersOnly, api.CommentPolicyPreModeration, api.CommentPolicyClosed:
		return p.MinFollowDays >= 0 && p.MinFollowDays <= 3650
	case api.CommentPolicyFollowersMinDays:
		return p.MinFollowDays >= 1 && p.MinFollowDays <= 3650
	default:
		return false
	}
}

func normalizeTags(in []string) ([]string, bool) {
	if len(in) > maxTagsCount {
		return nil, false
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > maxTagRunes {
			return nil, false
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out, true
}
