package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/template"
)

const (
	maxCircleNameRunes  = 60
	maxCircleSlugLen    = 48
	maxDescriptionRunes = 500
	maxCategoryRunes    = 40
	maxRulesRunes       = 4000
	maxPromptRunes      = 500
	maxQuizQuestions    = 20
	maxQuizOptions      = 6
	maxReasonRunes      = 500
	maxFlairNameRunes   = 40
	maxPostTitleRunes   = 160
	maxPostBodyRunes    = 40000
	maxPostMediaKeys    = 16
	maxTagIDsCount      = 20
	maxSearchQueryRunes = 100
	defaultImageMaxByte = 10 * 1024 * 1024
	hardImageMaxByte    = 20 * 1024 * 1024
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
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

// DirectUploadGrant structurally matches assets.purpose-upload@1.
type DirectUploadGrant = domain.DirectUploadGrant

// PurposeUploadSigner structurally matches assets.purpose-upload@1.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// PatternClassifier structurally matches patterncheck.classifier@1.
type PatternClassifier = template.PatternClassifier

// BlockRuleSet structurally matches blocking.content-policy@1.0.0.
type BlockRuleSet = domain.BlockRuleSet

// ContentPolicy structurally matches blocking.content-policy@1.0.0.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0.
type ResolvedTagCard = domain.ResolvedTagCard

// TagResolver structurally matches tags.resolve@1.0.0.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// ArticleBoard structurally matches articles.circle-board@1 so unified circle-mounted
// rich documents live in domains.articles while legacy circle-posts endpoints remain 100% compatible.
type ArticleBoard interface {
	CreateCirclePost(ctx context.Context, in domain.CircleBoardCreateInput) (domain.CircleBoardPost, error)
	GetCirclePost(ctx context.Context, postID string) (domain.CircleBoardPost, bool, error)
	ListCirclePosts(ctx context.Context, q domain.CircleBoardListQuery) ([]domain.CircleBoardPost, int64, error)
	ListCircleEssence(ctx context.Context, q domain.CircleBoardListQuery) (domain.CircleBoardEssenceResult, error)
	UpdateCirclePost(ctx context.Context, in domain.CircleBoardUpdateInput) (domain.CircleBoardPost, bool, error)
	DeleteCirclePostByAuthor(ctx context.Context, postID, actorAccountID string, now int64) (bool, error)
	BumpCirclePost(ctx context.Context, postID string, replyDelta, repliedAt int64, hotGravity float64) (domain.CircleBoardPost, bool, error)
	SetCirclePostPinned(ctx context.Context, postID string, pinned bool, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error)
	SetCirclePostEssence(ctx context.Context, postID string, essence bool, category, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error)
	SetCirclePostLocked(ctx context.Context, postID string, locked bool, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error)
	EjectCirclePostByModerator(ctx context.Context, postID, actorAccountID string, actorUID int64, reason string, now int64) (bool, error)
	ResolveCommentTarget(ctx context.Context, postRef, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error)
}

// Handlers binds all HTTP routes owned by domains.circles.
type Handlers struct {
	Store         api.Store
	ArticleBoard  ArticleBoard
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	ContentFilter contentfilter.Checker
	Patterns      PatternClassifier
	Accounts      AccountDirectory
	Profiles      ProfileCards
	ContentPolicy ContentPolicy
	Tags          TagResolver
	PurposeUpload PurposeUploadSigner
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

// Register contributes all HTTP endpoints owned by domains.circles.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// Circles CRUD, directory & media upload
		{Method: http.MethodPost, Path: "/api/v1/circles/media-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createMediaUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/circles", Handle: h.Guard.RequireActiveSession(h.createCircle)},
		{Method: http.MethodGet, Path: "/api/v1/circles", Handle: h.Guard.Optional(h.listCircles)},
		{Method: http.MethodGet, Path: "/api/v1/me/circles", Handle: h.Guard.RequireSession(h.listMyCircles)},
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}", Handle: h.Guard.Optional(h.getCircle)},
		{Method: http.MethodPatch, Path: "/api/v1/circles/{circleId}", Handle: h.Guard.RequireActiveSession(h.updateCircle)},

		// 4-mode admission, join requests & private invites
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/join", Handle: h.Guard.RequireActiveSession(h.joinCircle)},
		{Method: http.MethodDelete, Path: "/api/v1/circles/{circleId}/join", Handle: h.Guard.RequireSession(h.leaveCircle)},
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/join-requests", Handle: h.Guard.RequireSession(h.listJoinRequests)},
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/join-requests/{requestId}/approve", Handle: h.Guard.RequireActiveSession(h.approveJoinRequest)},
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/join-requests/{requestId}/reject", Handle: h.Guard.RequireActiveSession(h.rejectJoinRequest)},
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/invites", Handle: h.Guard.RequireActiveSession(h.createInvite)},

		// Sub-flairs & structured post template validation
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/flairs", Handle: h.Guard.Optional(h.listFlairs)},
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/flairs", Handle: h.Guard.RequireActiveSession(h.createFlair)},
		{Method: http.MethodPatch, Path: "/api/v1/circles/{circleId}/flairs/{flairId}", Handle: h.Guard.RequireActiveSession(h.updateFlair)},
		{Method: http.MethodDelete, Path: "/api/v1/circles/{circleId}/flairs/{flairId}", Handle: h.Guard.RequireActiveSession(h.deleteFlair)},

		// Circle posts CRUD, dual-mode listing & reply bump
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/posts", Handle: h.Guard.RequireActiveSession(h.createPost)},
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/posts", Handle: h.Guard.Optional(h.listPosts)},
		{Method: http.MethodGet, Path: "/api/v1/circle-posts/{postId}", Handle: h.Guard.Optional(h.getPost)},
		{Method: http.MethodPatch, Path: "/api/v1/circle-posts/{postId}", Handle: h.Guard.RequireActiveSession(h.updatePost)},
		{Method: http.MethodDelete, Path: "/api/v1/circle-posts/{postId}", Handle: h.Guard.RequireSession(h.deletePost)},
		{Method: http.MethodPost, Path: "/api/v1/circle-posts/{postId}/bump", Handle: h.Guard.RequireActiveSession(h.bumpPost)},

		// Autonomous moderation hierarchy, post governance, bans & public mod logs
		{Method: http.MethodPut, Path: "/api/v1/circles/{circleId}/members/{uid}/role", Handle: h.Guard.RequireActiveSession(h.updateMemberRole)},
		{Method: http.MethodPut, Path: "/api/v1/circle-posts/{postId}/pin", Handle: h.Guard.RequireActiveSession(h.pinPost)},
		{Method: http.MethodDelete, Path: "/api/v1/circle-posts/{postId}/pin", Handle: h.Guard.RequireActiveSession(h.unpinPost)},
		{Method: http.MethodPut, Path: "/api/v1/circle-posts/{postId}/essence", Handle: h.Guard.RequireActiveSession(h.essencePost)},
		{Method: http.MethodDelete, Path: "/api/v1/circle-posts/{postId}/essence", Handle: h.Guard.RequireActiveSession(h.unessencePost)},
		{Method: http.MethodPut, Path: "/api/v1/circle-posts/{postId}/lock", Handle: h.Guard.RequireActiveSession(h.lockPost)},
		{Method: http.MethodDelete, Path: "/api/v1/circle-posts/{postId}/lock", Handle: h.Guard.RequireActiveSession(h.unlockPost)},
		{Method: http.MethodPost, Path: "/api/v1/circle-posts/{postId}/remove", Handle: h.Guard.RequireActiveSession(h.removePost)},
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/bans", Handle: h.Guard.RequireActiveSession(h.createBan)},
		{Method: http.MethodDelete, Path: "/api/v1/circles/{circleId}/bans/{uid}", Handle: h.Guard.RequireActiveSession(h.liftBan)},
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/bans", Handle: h.Guard.RequireSession(h.listBans)},
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/mod-logs", Handle: h.Guard.Optional(h.listModLogs)},

		// Daily check-in, rank title ladder & essence knowledge base
		{Method: http.MethodPost, Path: "/api/v1/circles/{circleId}/check-in", Handle: h.Guard.RequireActiveSession(h.checkIn)},
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/ranks", Handle: h.Guard.Optional(h.getRanks)},
		{Method: http.MethodPut, Path: "/api/v1/circles/{circleId}/ranks", Handle: h.Guard.RequireActiveSession(h.updateRanks)},
		{Method: http.MethodGet, Path: "/api/v1/circles/{circleId}/essence", Handle: h.Guard.Optional(h.listEssence)},

		// Site admin circle governance & approval
		{Method: http.MethodGet, Path: "/api/v1/admin/circles", Permission: "admin.circles.moderate", Handle: h.Guard.RequirePermission("admin.circles.moderate", h.adminListCircles)},
		{Method: http.MethodGet, Path: "/api/v1/admin/circles/pending", Permission: "admin.circles.moderate", Handle: h.Guard.RequirePermission("admin.circles.moderate", h.adminListPending)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/circles/{circleId}", Permission: "admin.circles.moderate", Handle: h.Guard.RequirePermission("admin.circles.moderate", h.adminUpdateCircle)},
		{Method: http.MethodPost, Path: "/api/v1/admin/circles/{circleId}/approve", Permission: "admin.circles.moderate", Handle: h.Guard.RequirePermission("admin.circles.moderate", h.adminApprove)},
		{Method: http.MethodPost, Path: "/api/v1/admin/circles/{circleId}/reject", Permission: "admin.circles.moderate", Handle: h.Guard.RequirePermission("admin.circles.moderate", h.adminReject)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "circles"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "circles.rate_limited", nil)
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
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
	return &api.IPRegion{CountryCode: loc.CountryCode, RegionName: region}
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

func (h Handlers) filterText(ctx context.Context, text string) (string, contentfilter.Action) {
	dec := contentfilter.Check(ctx, h.ContentFilter, text)
	if dec.Action == contentfilter.ActionMask {
		return dec.Sanitized, dec.Action
	}
	return text, dec.Action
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

func (h Handlers) decodeOptionalBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		if r.Body != nil {
			// Empty request bodies hold no JSON payload and can be discarded cleanly.
			_, _ = io.Copy(io.Discard, r.Body)
		}
		return true
	}
	return h.Responder.Decode(w, r, dst)
}

func (h Handlers) requireCircle(w http.ResponseWriter, r *http.Request) (api.Circle, bool) {
	circleID := strings.TrimSpace(r.PathValue("circleId"))
	if circleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
		return api.Circle{}, false
	}
	circle, err := h.Store.GetCircle(r.Context(), circleID)
	if errors.Is(err, api.ErrCircleNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
		return api.Circle{}, false
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return api.Circle{}, false
	}
	return circle, true
}

func (h Handlers) requireCircleMinRole(w http.ResponseWriter, r *http.Request, circleID, accountID, minRole string) (api.Member, bool) {
	mem, ok, err := h.Store.GetMember(r.Context(), circleID, accountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return api.Member{}, false
	}
	if !ok || api.RoleRank(mem.Role) < api.RoleRank(minRole) {
		h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
		return api.Member{}, false
	}
	return mem, true
}

func (h Handlers) ensureReadableCircle(w http.ResponseWriter, r *http.Request, circle api.Circle, viewer *access.Principal) bool {
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	if circle.Status != api.CircleStatusActive {
		if viewerID != "" && viewerID == circle.OwnerAccountID {
			return true
		}
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
		return false
	}
	if circle.JoinMode == api.JoinModeInvitePrivate {
		if viewerID == "" {
			h.writeErr(w, r, http.StatusForbidden, "circles.private_circle")
			return false
		}
		_, isMember, err := h.Store.GetMember(r.Context(), circle.CircleID, viewerID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
			return false
		}
		if !isMember {
			h.writeErr(w, r, http.StatusForbidden, "circles.private_circle")
			return false
		}
	}
	return true
}

func (h Handlers) createMediaUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in MediaUploadSessionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	rawPurpose := strings.ToLower(strings.TrimSpace(in.Purpose))
	var assetPurpose string
	switch rawPurpose {
	case "icon", "circle-icon":
		assetPurpose = api.PurposeCircleIcon
	case "banner", "circle-banner":
		assetPurpose = api.PurposeCircleBanner
	case "post-image", "circle-post-image":
		assetPurpose = api.PurposeCirclePostImage
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_purpose")
		return
	}
	contentType := strings.TrimSpace(in.ContentType)
	if contentType == "" {
		contentType = "image/*"
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	maxBytes := in.MaxBytes
	if maxBytes == 0 {
		maxBytes = defaultImageMaxByte
	}
	if maxBytes < 0 || maxBytes > hardImageMaxByte {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "circles.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, assetPurpose, contentType, maxBytes)
	if err != nil || grant.AssetKey == "" || grant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, MediaUploadGrantDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
		Purpose:   rawPurpose,
	})
}

func (h Handlers) createCircle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in CreateCircleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > maxCircleNameRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if slug == "" {
		slug = deriveSlug(name)
	}
	if !validSlug(slug) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > maxDescriptionRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	category := strings.ToLower(strings.TrimSpace(in.Category))
	if category == "" || utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	rules := strings.TrimSpace(in.Rules)
	if utf8.RuneCountInString(rules) > maxRulesRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	appPrompt := strings.TrimSpace(in.ApplicationPrompt)
	if utf8.RuneCountInString(appPrompt) > maxPromptRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}

	joinMode := strings.ToLower(strings.TrimSpace(in.JoinMode))
	if joinMode == "" {
		joinMode = api.JoinModeOpen
	}
	if !validJoinMode(joinMode) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	quiz, passScore, ok := normalizeQuiz(joinMode, in.QuizQuestions, in.QuizPassScore)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}

	var act contentfilter.Action
	if name, act = h.filterText(r.Context(), name); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	}
	if desc, act = h.filterText(r.Context(), desc); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	}
	if rules, act = h.filterText(r.Context(), rules); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	}
	if appPrompt, act = h.filterText(r.Context(), appPrompt); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	}

	cfg := h.settings(r.Context())
	status := api.CircleStatusPending
	if cfg.CreationApprovalMode == api.ApprovalModeAuto {
		status = api.CircleStatusActive
	}

	circle, member, err := h.Store.CreateCircle(r.Context(), api.CreateCircleInput{
		Slug:              slug,
		Name:              name,
		Description:       desc,
		Category:          category,
		Icon:              strings.TrimSpace(in.Icon),
		Banner:            strings.TrimSpace(in.Banner),
		Rules:             rules,
		JoinMode:          joinMode,
		QuizQuestions:     quiz,
		QuizPassScore:     passScore,
		ApplicationPrompt: appPrompt,
		RankLadder:        cfg.DefaultRankLadder,
		Status:            status,
		OwnerAccountID:    p.AccountID,
		OwnerUID:          p.UID,
		MaxCirclesPerUser: cfg.MaxCirclesPerUser,
		Now:               h.nowMillis(),
	})
	switch {
	case errors.Is(err, api.ErrCircleLimitReached):
		h.writeErr(w, r, http.StatusForbidden, "circles.limit_reached")
	case errors.Is(err, api.ErrCircleSlugTaken):
		h.writeErr(w, r, http.StatusConflict, "circles.slug_taken")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "circles.asset_ownership_mismatch")
	case errors.Is(err, api.ErrConflict):
		h.writeErr(w, r, http.StatusConflict, "circles.conflict")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		ladder := config.EffectiveLadder(circle.RankLadder, cfg.DefaultRankLadder)
		h.Responder.Created(w, r, toCircleDetail(circle, ladder, &member, true))
	}
}

func (h Handlers) listCircles(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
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

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = api.CircleSortPopular
	}
	if sortMode != api.CircleSortPopular && sortMode != api.CircleSortLatest {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination")
		return
	}
	category := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}

	rows, total, err := h.Store.ListCircles(r.Context(), api.ListCirclesQuery{
		Category: category,
		Query:    search,
		Sort:     sortMode,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	items := make([]CircleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toCircleSummary(row))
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

func (h Handlers) listMyCircles(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListMyCircles(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	items := make([]MyCircleDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, MyCircleDTO{
			Circle:     toCircleSummary(row.Circle),
			Membership: toMemberDTO(row.Membership, nil),
		})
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

func (h Handlers) getCircle(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	if circle.Status != api.CircleStatusActive && (viewerID == "" || viewerID != circle.OwnerAccountID) {
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
		return
	}
	var memPtr *api.Member
	includeAnswers := false
	if viewerID != "" {
		mem, isMem, err := h.Store.GetMember(r.Context(), circle.CircleID, viewerID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
			return
		}
		if isMem {
			memPtr = &mem
			includeAnswers = api.RoleRank(mem.Role) >= api.RoleRank(api.RoleAdmin)
		}
	}
	cfg := h.settings(r.Context())
	ladder := config.EffectiveLadder(circle.RankLadder, cfg.DefaultRankLadder)
	h.Responder.OK(w, r, toCircleDetail(circle, ladder, memPtr, includeAnswers))
}

func (h Handlers) updateCircle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	mem, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleAdmin)
	if !ok {
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawBody, &rawMap); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	var in UpdateCircleRequest
	dec := json.NewDecoder(strings.NewReader(string(rawBody)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	_, in.QuizQuestionsSet = rawMap["quizQuestions"]

	upd := api.UpdateCircleInput{
		CircleID:       circle.CircleID,
		ActorAccountID: p.AccountID,
		Now:            h.nowMillis(),
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || utf8.RuneCountInString(n) > maxCircleNameRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		if n, act = h.filterText(r.Context(), n); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		upd.Name = &n
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > maxDescriptionRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		if d, act = h.filterText(r.Context(), d); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		upd.Description = &d
	}
	if in.Category != nil {
		c := strings.ToLower(strings.TrimSpace(*in.Category))
		if c == "" || utf8.RuneCountInString(c) > maxCategoryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		upd.Category = &c
	}
	if in.Icon != nil {
		v := strings.TrimSpace(*in.Icon)
		upd.Icon = &v
	}
	if in.Banner != nil {
		v := strings.TrimSpace(*in.Banner)
		upd.Banner = &v
	}
	if in.Rules != nil {
		v := strings.TrimSpace(*in.Rules)
		if utf8.RuneCountInString(v) > maxRulesRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		if v, act = h.filterText(r.Context(), v); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		upd.Rules = &v
	}
	if in.ApplicationPrompt != nil {
		v := strings.TrimSpace(*in.ApplicationPrompt)
		if utf8.RuneCountInString(v) > maxPromptRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		if v, act = h.filterText(r.Context(), v); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		upd.ApplicationPrompt = &v
	}

	effectiveMode := circle.JoinMode
	if in.JoinMode != nil {
		m := strings.ToLower(strings.TrimSpace(*in.JoinMode))
		if !validJoinMode(m) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		effectiveMode = m
		upd.JoinMode = &m
	}

	if in.QuizQuestionsSet || in.QuizPassScore != nil || effectiveMode == api.JoinModeQuiz {
		questions := in.QuizQuestions
		if !in.QuizQuestionsSet {
			questions = make([]QuizQuestionDTO, len(circle.QuizQuestions))
			for i, q := range circle.QuizQuestions {
				idx := q.CorrectIndex
				questions[i] = QuizQuestionDTO{Prompt: q.Prompt, Options: q.Options, CorrectIndex: &idx}
			}
		}
		passScore := circle.QuizPassScore
		if in.QuizPassScore != nil {
			passScore = *in.QuizPassScore
		}
		quiz, normPass, valid := normalizeQuiz(effectiveMode, questions, passScore)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		if in.QuizQuestionsSet {
			upd.QuizQuestions = quiz
			upd.QuizQuestionsSet = true
		}
		if in.QuizPassScore != nil || effectiveMode == api.JoinModeQuiz {
			upd.QuizPassScore = &normPass
		}
	}

	saved, err := h.Store.UpdateCircle(r.Context(), upd)
	switch {
	case errors.Is(err, api.ErrCircleNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "circles.asset_ownership_mismatch")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cfg := h.settings(r.Context())
		ladder := config.EffectiveLadder(saved.RankLadder, cfg.DefaultRankLadder)
		h.Responder.OK(w, r, toCircleDetail(saved, ladder, &mem, true))
	}
}

func validJoinMode(mode string) bool {
	switch mode {
	case api.JoinModeOpen, api.JoinModeQuiz, api.JoinModeApplication, api.JoinModeInvitePrivate:
		return true
	default:
		return false
	}
}

func validSlug(slug string) bool {
	if len(slug) < 2 || len(slug) > maxCircleSlugLen {
		return false
	}
	if slug[0] == '-' || slug[len(slug)-1] == '-' {
		return false
	}
	for i := 0; i < len(slug); i++ {
		c := slug[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func deriveSlug(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= maxCircleSlugLen {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) < 2 {
		return "circle-" + strings.ReplaceAll(time.Now().UTC().Format("150405.000"), ".", "")
	}
	return out
}

func normalizeQuiz(mode string, in []QuizQuestionDTO, passScore int) ([]api.QuizQuestion, int, bool) {
	if mode != api.JoinModeQuiz {
		return nil, 0, true
	}
	if len(in) == 0 || len(in) > maxQuizQuestions {
		return nil, 0, false
	}
	out := make([]api.QuizQuestion, 0, len(in))
	for _, q := range in {
		prompt := strings.TrimSpace(q.Prompt)
		if prompt == "" || utf8.RuneCountInString(prompt) > maxPromptRunes {
			return nil, 0, false
		}
		if len(q.Options) < 2 || len(q.Options) > maxQuizOptions {
			return nil, 0, false
		}
		opts := make([]string, len(q.Options))
		for i, o := range q.Options {
			trimmed := strings.TrimSpace(o)
			if trimmed == "" || utf8.RuneCountInString(trimmed) > maxPromptRunes {
				return nil, 0, false
			}
			opts[i] = trimmed
		}
		if q.CorrectIndex == nil || *q.CorrectIndex < 0 || *q.CorrectIndex >= len(opts) {
			return nil, 0, false
		}
		out = append(out, api.QuizQuestion{
			Prompt:       prompt,
			Options:      opts,
			CorrectIndex: *q.CorrectIndex,
		})
	}
	if passScore <= 0 {
		passScore = len(out)
	}
	if passScore > len(out) {
		return nil, 0, false
	}
	return out, passScore, true
}
