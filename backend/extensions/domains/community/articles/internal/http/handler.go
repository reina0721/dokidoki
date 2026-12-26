// Package httpapi implements the HTTP transport handlers for domains.articles.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/unlock"
)

const (
	maxTitleRunes           = 200
	maxSubtitleRunes        = 240
	maxSummaryRunes         = 500
	maxChangeSummaryRune    = 300
	maxTagsCount            = 16
	maxTagRunes             = 40
	maxTagIDsCount          = 20
	maxPartitionLen         = 64
	maxPasswordRunes        = 128
	maxRoleLabelRunes       = 32
	maxFilenameRunes        = 180
	maxAttachmentDescRunes  = 300
	maxRequiredTierIDLen    = 128
	maxDisclosureLabelRunes = 120
	maxSearchQueryRunes     = 100
	defaultImageMaxBytes    = 10 * 1024 * 1024
	hardImageMaxBytes       = 20 * 1024 * 1024
	defaultRichBodyMaxBytes = 4 * 1024 * 1024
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
type AccountSummary = domain.AccountSummary

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = domain.ProfileCard

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.
type InteractionPrivacy = domain.InteractionPrivacy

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
type DirectUploadGrant = domain.DirectUploadGrant

// PurposeUploadSigner structurally matches assets.purpose-upload@1.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// EmbedLookup structurally matches content.embed-lookup@1.
type EmbedLookup interface {
	BatchResolveEmbeds(ctx context.Context, viewerAccountID string, refs []content.EmbedRef) (map[string]content.EmbedCard, error)
}

// BlockRuleSet structurally matches blocking.content-policy@1.0.0.
type BlockRuleSet = domain.BlockRuleSet

// ContentPolicy structurally matches blocking.content-policy@1.0.0.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// WorkDisclosure structurally matches promotions.disclosures@1.0.0.
type WorkDisclosure = domain.WorkDisclosure

// DisclosureReader structurally matches promotions.disclosures@1.0.0.
type DisclosureReader interface {
	BatchWorkDisclosures(ctx context.Context, keys []string) (map[string]WorkDisclosure, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0.
type ResolvedTagCard = domain.ResolvedTagCard

// TagResolver structurally matches tags.resolve@1.0.0.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// CircleVenue structurally matches circles.venue@1.
type CircleVenue interface {
	InspectVenueAndValidateFlair(ctx context.Context, circleRef, actorAccountID, flairID string, rawValues map[string]string, now int64) (domain.CircleVenueAccess, error)
	BatchGetCircleCards(ctx context.Context, circleIDs []string) (map[string]domain.CircleVenueAccess, error)
	RecordExternalModLog(ctx context.Context, rec domain.CircleModAuditRecord) error
	IncrementPostCount(ctx context.Context, circleID string, delta int64, now int64) error
}

// PartitionValidator structurally matches discovery.partitions@1.
type PartitionValidator interface {
	ValidatePartition(ctx context.Context, partitionSlug, subPartitionSlug string) (bool, error)
}

// Handlers binds all HTTP routes owned by domains.articles.
type Handlers struct {
	Store         api.Store
	Views         api.ViewCounter
	Richtext      *richtext.Processor
	UnlockSigner  *unlock.Signer
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	ContentFilter contentfilter.Checker
	Objects       objectstore.Store
	Venue         CircleVenue
	Partitions    PartitionValidator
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
	Random        io.Reader
}

func (h Handlers) processor() *richtext.Processor {
	if h.Richtext != nil {
		return h.Richtext
	}
	return richtext.New()
}

func (h Handlers) unlockSigner() *unlock.Signer {
	if h.UnlockSigner != nil {
		return h.UnlockSigner
	}
	return defaultFallbackSigner
}

var defaultFallbackSigner = unlock.NewSigner(nil)

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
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
		{Method: http.MethodPost, Path: "/api/v1/articles/attachment-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createAttachmentUploadSession)},

		// Isolated working drafts & dual-track publish
		{Method: http.MethodPost, Path: "/api/v1/articles/drafts", Handle: h.Guard.RequireActiveSession(h.createWorkingDraft)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/working-draft", Handle: h.Guard.RequireSession(h.getWorkingDraft)},
		{Method: http.MethodPut, Path: "/api/v1/articles/{articleId}/working-draft", Handle: h.Guard.RequireActiveSession(h.saveWorkingDraft)},
		{Method: http.MethodDelete, Path: "/api/v1/articles/{articleId}/working-draft", Handle: h.Guard.RequireSession(h.discardWorkingDraft)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/publish", Handle: h.Guard.RequireActiveSession(h.publishWorkingDraft)},

		// Article detail, unlock, views, update & delete
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}", Handle: h.Guard.Optional(h.getArticle)},
		{Method: http.MethodPatch, Path: "/api/v1/articles/{articleId}", Handle: h.Guard.RequireActiveSession(h.updateArticle)},
		{Method: http.MethodDelete, Path: "/api/v1/articles/{articleId}", Handle: h.Guard.RequireSession(h.deleteArticle)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/unlock", Handle: h.Guard.Optional(h.unlockArticle)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/views", Handle: h.Guard.Optional(h.recordView)},

		// Controlled non-image attachments
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/attachments", Handle: h.Guard.RequireActiveSession(h.bindAttachment)},
		{Method: http.MethodDelete, Path: "/api/v1/articles/{articleId}/attachments/{attachmentId}", Handle: h.Guard.RequireSession(h.deleteAttachment)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/attachments/{attachmentId}/download", Handle: h.Guard.Optional(h.downloadAttachment)},

		// Multi-author collaborator handshake
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/collaborators", Handle: h.Guard.Optional(h.listCollaborators)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/collaborators", Handle: h.Guard.RequireActiveSession(h.inviteCollaborator)},
		{Method: http.MethodDelete, Path: "/api/v1/articles/{articleId}/collaborators/{uid}", Handle: h.Guard.RequireSession(h.removeCollaborator)},
		{Method: http.MethodGet, Path: "/api/v1/me/article-collaborations", Handle: h.Guard.RequireSession(h.listMyCollaborations)},
		{Method: http.MethodPost, Path: "/api/v1/me/article-collaborations/{articleId}/accept", Handle: h.Guard.RequireActiveSession(h.acceptCollaboration)},
		{Method: http.MethodPost, Path: "/api/v1/me/article-collaborations/{articleId}/decline", Handle: h.Guard.RequireActiveSession(h.declineCollaboration)},

		// Single-circle mounting & non-destructive moderator ejection
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/circle-mount", Handle: h.Guard.RequireActiveSession(h.mountCircle)},
		{Method: http.MethodDelete, Path: "/api/v1/articles/{articleId}/circle-mount", Handle: h.Guard.RequireActiveSession(h.unmountCircle)},

		// Immutable revision history, diffs & reader errata
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/revisions", Handle: h.Guard.Optional(h.listRevisions)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/revisions/{revision}", Handle: h.Guard.Optional(h.getRevision)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/revisions/{fromRev}/diff/{toRev}", Handle: h.Guard.Optional(h.diffRevisions)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/errata", Handle: h.Guard.RequireActiveSession(h.createErrata)},
		{Method: http.MethodGet, Path: "/api/v1/articles/{articleId}/errata", Handle: h.Guard.Optional(h.listErrata)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/errata/{errataId}/accept", Handle: h.Guard.RequireActiveSession(h.acceptErrata)},
		{Method: http.MethodPost, Path: "/api/v1/articles/{articleId}/errata/{errataId}/reject", Handle: h.Guard.RequireActiveSession(h.rejectErrata)},

		// Serialized anthologies & subscriptions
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

		// Site admin moderation
		{Method: http.MethodGet, Path: "/api/v1/admin/articles", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminListArticles)},
		{Method: http.MethodGet, Path: "/api/v1/admin/articles/pending", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminListPending)},
		{Method: http.MethodGet, Path: "/api/v1/admin/articles/pending/{articleId}", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminGetPending)},
		{Method: http.MethodGet, Path: "/api/v1/admin/articles/{articleId}", Permission: "admin.articles.moderate", Handle: h.Guard.RequirePermission("admin.articles.moderate", h.adminGetArticle)},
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

func (h Handlers) writeErrWithParams(w http.ResponseWriter, r *http.Request, status int, code string, params map[string]any, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, params, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "articles.rate_limited", nil)
}

func (h Handlers) decodeRichBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "articles.invalid_input")
		return false
	}
	maxBytes := int64(defaultRichBodyMaxBytes)
	if h.RuntimeCfg != nil {
		if pol := quota.BindUploadPolicy(h.RuntimeCfg)(); pol.RichJSONMaxBytes > 0 {
			maxBytes = pol.RichJSONMaxBytes
		}
	}
	limited := http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		var trailing json.RawMessage
		err = dec.Decode(&trailing)
		if errors.Is(err, io.EOF) {
			return true
		}
		if err == nil {
			err = errors.New("trailing JSON content")
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		h.writeErr(w, r, http.StatusRequestEntityTooLarge, "articles.invalid_content")
		return false
	}
	h.writeErr(w, r, http.StatusBadRequest, "articles.invalid_input")
	return false
}

func (h Handlers) extractUnlockToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get("X-Article-Unlock-Token")); tok != "" {
		return tok
	}
	return strings.TrimSpace(r.URL.Query().Get("unlockToken"))
}

func (h Handlers) filterContentText(ctx context.Context, text string) (string, contentfilter.Action) {
	dec := contentfilter.Check(ctx, h.ContentFilter, text)
	if dec.Action == contentfilter.ActionMask {
		return dec.Sanitized, dec.Action
	}
	return text, dec.Action
}

func (h Handlers) validatePartitionInput(w http.ResponseWriter, r *http.Request, part, subPart string) bool {
	if len(part) > maxPartitionLen || len(subPart) > maxPartitionLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_partition")
		return false
	}
	if part == "" && subPart != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_partition")
		return false
	}
	if part != "" && h.Partitions != nil {
		ok, err := h.Partitions.ValidatePartition(r.Context(), part, subPart)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return false
		}
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_partition")
			return false
		}
	}
	return true
}

func (h Handlers) validateCircleVenueForPost(
	w http.ResponseWriter,
	r *http.Request,
	actorAccountID, circleRef, flairID string,
	rawTemplateValues map[string]string,
) (canonicalCircleID string, privateCircle bool, validatedProps map[string]string, ok bool) {
	if circleRef == "" {
		if flairID != "" || len(rawTemplateValues) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return "", false, nil, false
		}
		return "", false, nil, true
	}
	if h.Venue == nil {
		return circleRef, false, rawTemplateValues, true
	}
	va, err := h.Venue.InspectVenueAndValidateFlair(r.Context(), circleRef, actorAccountID, flairID, rawTemplateValues, h.nowMillis())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return "", false, nil, false
	}
	if !va.Found || va.Status != "active" {
		h.writeErr(w, r, http.StatusNotFound, "articles.circle_not_found")
		return "", false, nil, false
	}
	if va.IsBanned {
		h.writeErr(w, r, http.StatusForbidden, "articles.circle_banned")
		return "", false, nil, false
	}
	if va.IsMuted {
		h.writeErr(w, r, http.StatusForbidden, "articles.circle_muted")
		return "", false, nil, false
	}
	if !va.IsMember {
		h.writeErr(w, r, http.StatusForbidden, "articles.circle_members_only")
		return "", false, nil, false
	}
	if flairID != "" && !va.FlairExists {
		h.writeErr(w, r, http.StatusNotFound, "articles.flair_not_found")
		return "", false, nil, false
	}
	if !va.TemplateValid {
		details := make([]transport.FieldError, len(va.TemplateIssues))
		for i, iss := range va.TemplateIssues {
			details[i] = transport.FieldError{Field: iss.Field, Code: iss.Code, Message: iss.Code}
		}
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.template_validation_failed", details...)
		return "", false, nil, false
	}
	return va.CircleID, va.JoinMode == "invite_private", va.ValidatedProps, true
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

func (h Handlers) fetchCircleBadgeMap(ctx context.Context, articles []api.Article) map[string]*CircleBadgeDTO {
	if h.Venue == nil || len(articles) == 0 {
		return nil
	}
	var ids []string
	for _, a := range articles {
		if a.CircleID != "" && !slices.Contains(ids, a.CircleID) {
			ids = append(ids, a.CircleID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	cards, err := h.Venue.BatchGetCircleCards(ctx, ids)
	if err != nil {
		return nil
	}
	out := make(map[string]*CircleBadgeDTO, len(cards))
	for id, c := range cards {
		out[id] = toCircleBadgeDTO(c, "")
	}
	return out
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

// evaluateArticleAccess checks lifecycle, blocking, circle privacy, compliance, and 9-mode visibility.
// When allowTrialPreview is true (GET /api/v1/articles/{articleId}), gated articles (followers_only,
// sponsors_only, vip_only, paid, password) return (allowed=true, previewOnly=true, gateKind=...)
// so the caller serves a 200 OK physically truncated trial preview instead of a hard 403 wall.
// When allowTrialPreview is false (revisions, diffs, errata, attachment downloads), full entitlement is required.
func (h Handlers) evaluateArticleAccess(
	w http.ResponseWriter,
	r *http.Request,
	viewer *access.Principal,
	art api.Article,
	allowTrialPreview bool,
) (allowed bool, previewOnly bool, gateKind string) {
	var viewerAccountID string
	if viewer != nil {
		viewerAccountID = viewer.AccountID
	}
	isOwner := viewerAccountID != "" && (viewerAccountID == art.AuthorAccountID || slices.Contains(art.CollaboratorAccountIDs, viewerAccountID))
	if isOwner {
		return true, false, ""
	}

	if art.Status != api.StatusPublished || art.Visibility == api.VisibilityPrivate {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return false, false, ""
	}
	if h.Blocking != nil && viewerAccountID != "" {
		blocked, byOther, _, err := h.Blocking.BlockRelations(r.Context(), viewerAccountID, art.AuthorAccountID, art.AuthorUID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return false, false, ""
		}
		if blocked || byOther {
			h.writeErr(w, r, http.StatusForbidden, "articles.user_blocked")
			return false, false, ""
		}
	}
	if h.Guard != nil {
		if _, ok := h.Guard.CheckCompliance(w, r, viewer, art.AgeRating, art.YouthPoolApproved); !ok {
			return false, false, ""
		}
	}

	// Private circle / circle_members_only isolation: never expose preview or metadata to outsiders.
	if art.Visibility == api.VisibilityCircleMembersOnly || art.CircleID != "" {
		if h.Venue != nil && art.CircleID != "" {
			va, err := h.Venue.InspectVenueAndValidateFlair(r.Context(), art.CircleID, viewerAccountID, "", nil, h.nowMillis())
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
				return false, false, ""
			}
			if (art.Visibility == api.VisibilityCircleMembersOnly || (va.Found && va.JoinMode == "invite_private")) &&
				(!va.Found || va.Status != "active" || !va.IsMember || va.IsBanned) {
				h.writeErr(w, r, http.StatusForbidden, "articles.circle_members_only")
				return false, false, ""
			}
		} else if art.Visibility == api.VisibilityCircleMembersOnly {
			h.writeErr(w, r, http.StatusForbidden, "articles.circle_members_only")
			return false, false, ""
		}
	}

	switch art.Visibility {
	case api.VisibilityPublic, api.VisibilityUnlisted, api.VisibilityCircleMembersOnly:
		return true, false, ""

	case api.VisibilityFollowersOnly:
		isFollower := false
		if viewerAccountID != "" && h.Following != nil {
			following, err := h.Following.IsFollowing(r.Context(), viewerAccountID, art.AuthorAccountID)
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
				return false, false, ""
			}
			isFollower = following
		}
		if isFollower {
			return true, false, ""
		}
		if allowTrialPreview {
			return true, true, api.VisibilityFollowersOnly
		}
		h.writeErr(w, r, http.StatusForbidden, "articles.followers_only")
		return false, false, ""

	case api.VisibilityPassword:
		tok := h.extractUnlockToken(r)
		if h.unlockSigner().Verify(tok, art.ArticleID, art.PasswordHash, h.nowMillis()) {
			return true, false, ""
		}
		if allowTrialPreview {
			return true, true, api.VisibilityPassword
		}
		h.writeErr(w, r, http.StatusForbidden, "articles.password_required")
		return false, false, ""

	case api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
		// An explicit 100%-free anthology sample chapter (isTrialPreview=true without paywall_divider) passes through in full.
		if art.IsTrialPreview && art.PaywallAfterBlockID == "" {
			return true, false, ""
		}
		entitled := false
		if viewerAccountID != "" && h.Entitlements != nil {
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
				return false, false, ""
			}
			entitled = dec.Allowed
		}
		if entitled {
			return true, false, ""
		}
		if allowTrialPreview {
			return true, true, art.Visibility
		}
		h.writeErr(w, r, http.StatusForbidden, "articles.entitlement_required")
		return false, false, ""

	default:
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return false, false, ""
	}
}

// checkArticleReadable enforces full read access on sub-resource endpoints (revisions, diffs, errata, downloads).
func (h Handlers) checkArticleReadable(w http.ResponseWriter, r *http.Request, viewer *access.Principal, art api.Article) bool {
	ok, _, _ := h.evaluateArticleAccess(w, r, viewer, art, false)
	return ok
}

func (h Handlers) writeRichtextError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, richtext.ErrInvalidFormat):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_format")
	case errors.Is(err, richtext.ErrInvalidEmbed):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_embed")
	case errors.Is(err, richtext.ErrMultiplePaywalls):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.multiple_paywalls")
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
	pg, errs := transport.ParseOffsetPage(q, 20, 100, []string{"createdAt", "viewCount", "updatedAt", "hotScore", "lastRepliedAt"}, "createdAt", "desc")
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
	partition := strings.TrimSpace(q.Get("partition"))
	subPartition := strings.TrimSpace(q.Get("subPartition"))
	circleID := strings.TrimSpace(q.Get("circleId"))
	flairID := strings.TrimSpace(q.Get("flairId"))
	venueFilter := strings.ToLower(strings.TrimSpace(q.Get("venue")))
	if venueFilter != "" && venueFilter != "all" && venueFilter != "circle" && venueFilter != "standalone" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	var hasMath, hasCode, hasAttachments bool
	if raw := strings.TrimSpace(q.Get("hasMath")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		hasMath = parsed
	}
	if raw := strings.TrimSpace(q.Get("hasCode")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		hasCode = parsed
	}
	if raw := strings.TrimSpace(q.Get("hasAttachments")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		hasAttachments = parsed
	}

	excludedAuthors, excludedTagIDs, textMatch := h.resolveContentBlockPolicy(r.Context(), viewer)

	rows, total, err := h.Store.ListPublicArticles(r.Context(), api.ListArticlesQuery{
		AuthorUID:       authorUID,
		Partition:       partition,
		SubPartition:    subPartition,
		CircleID:        circleID,
		FlairID:         flairID,
		VenueFilter:     venueFilter,
		HasMath:         hasMath,
		HasCode:         hasCode,
		HasAttachments:  hasAttachments,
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
	circleBadges := h.fetchCircleBadgeMap(r.Context(), rows)

	items := make([]ArticleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		card, ok := cards[row.AuthorAccountID]
		sum := toArticleSummary(row, toAuthorCard(card, ok), disclosures["article:"+row.ArticleID])
		if circleBadges != nil && row.CircleID != "" {
			if cb := circleBadges[row.CircleID]; cb != nil {
				copied := *cb
				copied.FlairID = row.FlairID
				sum.Circle = &copied
			}
		}
		items = append(items, sum)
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
	authorIDs := make([]string, 0, len(rows))
	articleIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorAccountID)
		articleIDs = append(articleIDs, row.ArticleID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	disclosures := h.fetchDisclosures(r.Context(), articleIDs)
	circleBadges := h.fetchCircleBadgeMap(r.Context(), rows)

	items := make([]ArticleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		card, hasCard := cards[row.AuthorAccountID]
		sum := toArticleSummary(row, toAuthorCard(card, hasCard), disclosures["article:"+row.ArticleID])
		if circleBadges != nil && row.CircleID != "" {
			if cb := circleBadges[row.CircleID]; cb != nil {
				copied := *cb
				copied.FlairID = row.FlairID
				sum.Circle = &copied
			}
		}
		items = append(items, sum)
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
	if !h.decodeRichBody(w, r, &in) {
		return
	}

	title := strings.TrimSpace(in.Title)
	subtitle := strings.TrimSpace(in.Subtitle)
	summary := strings.TrimSpace(in.Summary)
	cover := strings.TrimSpace(in.Cover)
	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes ||
		utf8.RuneCountInString(subtitle) > maxSubtitleRunes ||
		utf8.RuneCountInString(summary) > maxSummaryRunes ||
		utf8.RuneCountInString(changeSummary) > maxChangeSummaryRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	partition := strings.TrimSpace(in.Partition)
	subPartition := strings.TrimSpace(in.SubPartition)
	if !h.validatePartitionInput(w, r, partition, subPartition) {
		return
	}

	circleID, privateCircle, tmplVals, ok := h.validateCircleVenueForPost(
		w, r, p.AccountID, strings.TrimSpace(in.CircleID), strings.TrimSpace(in.FlairID), in.TemplateValues,
	)
	if !ok {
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
	if privateCircle {
		visibility = api.VisibilityCircleMembersOnly
	} else if visibility == api.VisibilityCircleMembersOnly && circleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
		return
	}

	var passwordHash string
	if visibility == api.VisibilityPassword {
		pw := strings.TrimSpace(in.Password)
		if pw == "" || utf8.RuneCountInString(pw) > maxPasswordRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_password")
			return
		}
		hashed, err := unlock.HashPassword(pw, h.Random)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		passwordHash = hashed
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

	flagged := false
	if status != api.StatusDraft {
		var blocked bool
		title, subtitle, summary, status, flagged, blocked = h.applyPublishReviewDecision(
			r.Context(), title, subtitle, summary, processed.Markdown, status,
		)
		if blocked {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.content_blocked")
			return
		}
	}

	if errStatus, errCode, details := h.verifyEmbeds(r.Context(), p.AccountID, "", processed.EmbeddedRefs); errCode != "" {
		h.writeErr(w, r, errStatus, errCode, details...)
		return
	}

	saved, err := h.Store.CreateArticle(r.Context(), api.CreateArticleInput{
		AuthorAccountID:             p.AccountID,
		AuthorUID:                   p.UID,
		Title:                       title,
		Subtitle:                    subtitle,
		Summary:                     summary,
		Cover:                       cover,
		Format:                      processed.Format,
		Markdown:                    processed.Markdown,
		ASTBlocks:                   processed.ASTBlocks,
		SanitizedHTML:               processed.SanitizedHTML,
		TOC:                         processed.TOC,
		Paragraphs:                  processed.Paragraphs,
		PaywallAfterBlockID:         processed.PaywallAfterBlockID,
		WordCount:                   processed.WordCount,
		ReadingTimeSeconds:          processed.ReadingTimeSeconds,
		EmbeddedRefs:                processed.EmbeddedRefs,
		ImageKeys:                   processed.ImageKeys,
		HasMath:                     processed.HasMath,
		HasCode:                     processed.HasCode,
		Partition:                   partition,
		SubPartition:                subPartition,
		Tags:                        tags,
		TagIDs:                      tagIDs,
		CircleID:                    circleID,
		FlairID:                     strings.TrimSpace(in.FlairID),
		TemplateValues:              tmplVals,
		CircleOnly:                  in.CircleOnly && circleID != "",
		Visibility:                  visibility,
		PasswordHash:                passwordHash,
		RequiredTierID:              requiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             disclosureLabel,
		Status:                      status,
		Flagged:                     flagged,
		AgeRating:                   ageRating,
		CommentPolicy:               policy,
		IPRegion:                    h.resolveIPRegion(r),
		ChangeSummary:               changeSummary,
		Now:                         h.nowMillis(),
	})
	if errors.Is(err, api.ErrAssetOwnershipMismatch) {
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	detail := h.buildArticleDetailDTO(r.Context(), saved, p.AccountID, true, nil)
	h.Responder.Created(w, r, detail)
}

func (h Handlers) applyPublishReviewDecision(
	ctx context.Context,
	title, subtitle, summary, body, requestedStatus string,
) (outTitle, outSubtitle, outSummary, finalStatus string, flagged, blocked bool) {
	outTitle, tAct := h.filterContentText(ctx, title)
	outSubtitle, stAct := h.filterContentText(ctx, subtitle)
	outSummary, sumAct := h.filterContentText(ctx, summary)
	_, bodyAct := h.filterContentText(ctx, body)

	worst := tAct
	for _, a := range []contentfilter.Action{stAct, sumAct, bodyAct} {
		if a.Severity() > worst.Severity() {
			worst = a
		}
	}
	if worst == contentfilter.ActionReject {
		return outTitle, outSubtitle, outSummary, requestedStatus, false, true
	}

	finalStatus = requestedStatus
	cfg := h.settings(ctx)
	if finalStatus == api.StatusPublished {
		if cfg.PublishReviewMode == config.ReviewModeStrictPreReview || worst == contentfilter.ActionSilentQueue {
			finalStatus = api.StatusPending
		} else if worst == contentfilter.ActionPostThenReview {
			flagged = true
		}
	}
	return outTitle, outSubtitle, outSummary, finalStatus, flagged, false
}

func (h Handlers) getArticle(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	if articleRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}

	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	allowed, previewOnly, gateKind := h.evaluateArticleAccess(w, r, viewer, art, true)
	if !allowed {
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

	var gatePtr *api.AccessGate
	renderedArt := art
	if previewOnly {
		cfg := h.settings(r.Context())
		truncArt, gate := h.processor().TruncatePreview(art, cfg.DefaultPreviewBlocks, gateKind)
		renderedArt = truncArt
		gatePtr = &gate
	}

	detail := h.buildArticleDetailDTO(r.Context(), renderedArt, viewerAccountID, !previewOnly, gatePtr)
	h.Responder.OK(w, r, detail)
}

func (h Handlers) buildArticleDetailDTO(
	ctx context.Context,
	art api.Article,
	viewerAccountID string,
	includeAttachments bool,
	gate *api.AccessGate,
) ArticleDetailDTO {
	isAuthor := viewerAccountID != "" && viewerAccountID == art.AuthorAccountID
	collabs, _ := h.Store.ListCollaborators(ctx, art.ArticleID, isAuthor)

	accountIDs := []string{art.AuthorAccountID}
	for _, c := range collabs {
		if c.AccountID != "" && !slices.Contains(accountIDs, c.AccountID) {
			accountIDs = append(accountIDs, c.AccountID)
		}
	}
	cards := h.fetchProfileMap(ctx, accountIDs)
	disclosures := h.fetchDisclosures(ctx, []string{art.ArticleID})
	authorCard, hasAuthor := cards[art.AuthorAccountID]
	embeds := h.hydrateEmbeds(ctx, viewerAccountID, art.EmbeddedRefs)

	collabDTOs := make([]CollaboratorDTO, 0, len(collabs))
	for _, c := range collabs {
		uCard, hasU := cards[c.AccountID]
		collabDTOs = append(collabDTOs, toCollaboratorDTO(c, toAuthorCard(uCard, hasU)))
	}

	var attDTOs []AttachmentDTO
	if includeAttachments && art.AttachmentCount > 0 {
		if atts, aErr := h.Store.ListAttachments(ctx, art.ArticleID); aErr == nil {
			attDTOs = make([]AttachmentDTO, len(atts))
			for i, a := range atts {
				attDTOs[i] = toAttachmentDTO(a)
			}
		}
	}

	var circleBadge *CircleBadgeDTO
	if art.CircleID != "" && h.Venue != nil {
		if va, vErr := h.Venue.InspectVenueAndValidateFlair(ctx, art.CircleID, viewerAccountID, art.FlairID, nil, h.nowMillis()); vErr == nil && va.Found {
			circleBadge = toCircleBadgeDTO(va, art.FlairID)
		}
	}

	return toArticleDetail(
		art,
		toAuthorCard(authorCard, hasAuthor),
		embeds,
		attDTOs,
		collabDTOs,
		circleBadge,
		gate,
		disclosures["article:"+art.ArticleID],
	)
}

func (h Handlers) writeArticleDetail(w http.ResponseWriter, r *http.Request, art api.Article, viewerAccountID string) {
	detail := h.buildArticleDetailDTO(r.Context(), art, viewerAccountID, true, nil)
	detail.PublishReviewMode = h.settings(r.Context()).PublishReviewMode
	h.Responder.OK(w, r, detail)
}

func (h Handlers) updateArticle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	if articleRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}

	var in UpdateArticleRequest
	if !h.decodeRichBody(w, r, &in) {
		return
	}

	cur, err := h.Store.GetArticle(r.Context(), articleRef)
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
	if cur.CircleLocked && cur.CircleID != "" {
		h.writeErr(w, r, http.StatusConflict, "articles.circle_locked")
		return
	}

	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if utf8.RuneCountInString(changeSummary) > maxChangeSummaryRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	upd := api.UpdateArticleInput{
		ArticleID:      cur.ArticleID,
		ActorAccountID: p.AccountID,
		ChangeSummary:  changeSummary,
		IPRegion:       h.resolveIPRegion(r),
		Now:            h.nowMillis(),
	}

	effTitle := cur.Title
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		effTitle = t
		upd.Title = &t
	}
	effSubtitle := cur.Subtitle
	if in.Subtitle != nil {
		st := strings.TrimSpace(*in.Subtitle)
		if utf8.RuneCountInString(st) > maxSubtitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		effSubtitle = st
		upd.Subtitle = &st
	}
	effSummary := cur.Summary
	if in.Summary != nil {
		s := strings.TrimSpace(*in.Summary)
		if utf8.RuneCountInString(s) > maxSummaryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		effSummary = s
		upd.Summary = &s
	}
	if in.Cover != nil {
		c := strings.TrimSpace(*in.Cover)
		upd.Cover = &c
	}

	if in.Partition != nil || in.SubPartition != nil {
		effPart := cur.Partition
		if in.Partition != nil {
			effPart = strings.TrimSpace(*in.Partition)
			upd.Partition = &effPart
		}
		effSub := cur.SubPartition
		if in.SubPartition != nil {
			effSub = strings.TrimSpace(*in.SubPartition)
			upd.SubPartition = &effSub
		}
		if !h.validatePartitionInput(w, r, effPart, effSub) {
			return
		}
	}

	effCircleID := cur.CircleID
	privateCircle := cur.Visibility == api.VisibilityCircleMembersOnly
	if in.CircleID != nil || in.FlairID != nil || in.TemplateValues != nil {
		cRef := cur.CircleID
		if in.CircleID != nil {
			cRef = strings.TrimSpace(*in.CircleID)
		}
		fID := cur.FlairID
		if in.FlairID != nil {
			fID = strings.TrimSpace(*in.FlairID)
		}
		vals := cur.TemplateValues
		if in.TemplateValues != nil {
			vals = in.TemplateValues
		}
		canonCID, isPriv, validatedVals, vOK := h.validateCircleVenueForPost(w, r, p.AccountID, cRef, fID, vals)
		if !vOK {
			return
		}
		effCircleID = canonCID
		privateCircle = isPriv
		upd.CircleID = &canonCID
		upd.FlairID = &fID
		upd.TemplateValues = validatedVals
		upd.TemplateValuesSet = true
	}
	if in.CircleOnly != nil {
		co := *in.CircleOnly && effCircleID != ""
		upd.CircleOnly = &co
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

	effVis := cur.Visibility
	if in.Visibility != nil {
		v := strings.ToLower(strings.TrimSpace(*in.Visibility))
		if !validVisibility(v) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
			return
		}
		effVis = v
		upd.Visibility = &v
	}
	if privateCircle {
		clamped := api.VisibilityCircleMembersOnly
		effVis = clamped
		upd.Visibility = &clamped
	} else if effVis == api.VisibilityCircleMembersOnly && effCircleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
		return
	}

	if in.ClearPassword {
		empty := ""
		upd.PasswordHash = &empty
	} else if in.Password != nil && strings.TrimSpace(*in.Password) != "" {
		pw := strings.TrimSpace(*in.Password)
		if utf8.RuneCountInString(pw) > maxPasswordRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_password")
			return
		}
		hashed, hErr := unlock.HashPassword(pw, h.Random)
		if hErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		upd.PasswordHash = &hashed
	}
	if effVis == api.VisibilityPassword && cur.PasswordHash == "" && (upd.PasswordHash == nil || *upd.PasswordHash == "") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_password")
		return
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
	effStatus := cur.Status
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		if st != api.StatusDraft && st != api.StatusPending && st != api.StatusPublished && st != api.StatusArchived {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_status")
			return
		}
		effStatus = st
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

	effBody := cur.Markdown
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
			PrevBlocks:   cur.ASTBlocks,
			EmbeddedRefs: explicitEmbeds,
		})
		if procErr != nil {
			h.writeRichtextError(w, r, procErr)
			return
		}
		if errStatus, errCode, details := h.verifyEmbeds(r.Context(), p.AccountID, cur.ArticleID, processed.EmbeddedRefs); errCode != "" {
			h.writeErr(w, r, errStatus, errCode, details...)
			return
		}
		effBody = processed.Markdown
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
		upd.PaywallAfterBlockID = &processed.PaywallAfterBlockID
		upd.EmbeddedRefs = processed.EmbeddedRefs
		upd.ImageKeys = processed.ImageKeys
		upd.HasMath = &processed.HasMath
		upd.HasCode = &processed.HasCode
	}

	if effStatus != api.StatusDraft && (upd.ContentUpdated || upd.Title != nil || upd.Subtitle != nil || upd.Summary != nil || in.Status != nil) {
		fTitle, fSub, fSum, fStatus, flagged, blocked := h.applyPublishReviewDecision(
			r.Context(), effTitle, effSubtitle, effSummary, effBody, effStatus,
		)
		if blocked {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.content_blocked")
			return
		}
		if upd.Title != nil {
			upd.Title = &fTitle
		}
		if upd.Subtitle != nil {
			upd.Subtitle = &fSub
		}
		if upd.Summary != nil {
			upd.Summary = &fSum
		}
		if fStatus != effStatus {
			upd.Status = &fStatus
		}
		if flagged {
			upd.Flagged = &flagged
		}
	}

	saved, err := h.Store.UpdateArticle(r.Context(), upd)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
		return
	case errors.Is(err, api.ErrCircleLocked):
		h.writeErr(w, r, http.StatusConflict, "articles.circle_locked")
		return
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	detail := h.buildArticleDetailDTO(r.Context(), saved, p.AccountID, true, nil)
	h.Responder.OK(w, r, detail)
}

func (h Handlers) deleteArticle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	if articleRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	err := h.Store.DeleteArticle(r.Context(), articleRef, p.AccountID, false, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	default:
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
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
			_, _ = io.Copy(io.Discard, r.Body)
		}
		return true
	}
	return h.Responder.Decode(w, r, dst)
}

func validVisibility(v string) bool {
	switch v {
	case api.VisibilityPublic,
		api.VisibilityFollowersOnly,
		api.VisibilityCircleMembersOnly,
		api.VisibilitySponsorsOnly,
		api.VisibilityVIPOnly,
		api.VisibilityPaid,
		api.VisibilityPassword,
		api.VisibilityUnlisted,
		api.VisibilityPrivate:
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
