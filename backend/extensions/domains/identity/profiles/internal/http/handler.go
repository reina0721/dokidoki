package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/extlink"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

const (
	bannerMaxBytes       int64 = 10 << 20
	maxOnboardingTags          = 20
	maxOnboardingFollows       = 20
	maxPinnedWorks             = 3
	maxExternalLinks           = 10
	jobKindNamespace           = "profiles"
	jobKindVerifyExtLink       = jobKindNamespace + ".verify_extlink"
)

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type DirectUploadGrant = domain.DirectUploadGrant

type AvatarUploadSigner interface {
	AvatarUpload(ctx context.Context, uid int64) (string, string, error)
}

type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// GovernanceGuard structurally matches accounts.governance-guard@1.0.0.
type GovernanceGuard interface {
	CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (string, error)
	CheckRoleAssignment(ctx context.Context, actorAccountID string, targetUID int64, nextRoles []string) (string, error)
	IsProtectedRole(roleName string) bool
}

type Handlers struct {
	Store         api.Store
	Names         api.Names
	Accounts      AccountDirectory
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	AvatarUpload  AvatarUploadSigner
	PurposeUpload PurposeUploadSigner
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	SafeHTTP      extlink.SafeFetcher
	DNSResolver   extlink.TXTResolver
	Jobs          jobs.Enqueuer
	Governance    GovernanceGuard
	ServerRootURL string
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me", PATScope: "profile:read", Handle: h.Guard.RequireSession(h.getMe)},
		{Method: http.MethodPatch, Path: "/api/v1/me/profile", Handle: h.Guard.RequireActiveSession(h.patchMyProfile)},
		{Method: http.MethodGet, Path: "/api/v1/me/settings", Handle: h.Guard.RequireSession(h.getMySettings)},
		{Method: http.MethodPatch, Path: "/api/v1/me/settings", Handle: h.Guard.RequireSession(h.patchMySettings)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}", PATScope: "profile:read", Handle: h.Guard.Optional(h.getPublicProfile)},
		{Method: http.MethodGet, Path: "/api/v1/users/availability", PATScope: "profile:read", Handle: h.Guard.Optional(h.checkUsername)},
		{Method: http.MethodGet, Path: "/api/v1/admin/users", Permission: "admin.users.read", Handle: h.Guard.RequirePermission("admin.users.read", h.adminListUsers(false))},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/blocked", Permission: "admin.users.read", Handle: h.Guard.RequirePermission("admin.users.read", h.adminListUsers(true))},
		{Method: http.MethodPatch, Path: "/api/v1/admin/users/{uid}/profile", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminPatchProfile)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/profile/approve", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminApprove)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/profile/reject", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminReject)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/profile/clear", Permission: "admin.users.write", Handle: h.Guard.RequirePermission("admin.users.write", h.adminClear)},
		{Method: http.MethodGet, Path: "/api/v1/onboarding/recommendations", Handle: h.Guard.Optional(h.getOnboardingRecommendations)},
		{Method: http.MethodPut, Path: "/api/v1/me/onboarding", Handle: h.Guard.RequireActiveSession(h.completeOnboarding)},
		{Method: http.MethodPost, Path: "/api/v1/avatars/upload-sessions", Handle: h.Guard.RequireActiveSession(h.createAvatarUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/me/banner/upload-sessions", Handle: h.Guard.RequireActiveSession(h.createBannerUploadSession)},
		{Method: http.MethodPut, Path: "/api/v1/me/space/pinned-works", Handle: h.Guard.RequireActiveSession(h.putPinnedWorks)},
		{Method: http.MethodGet, Path: "/api/v1/me/external-links", Handle: h.Guard.RequireSession(h.getMyExternalLinks)},
		{Method: http.MethodPut, Path: "/api/v1/me/external-links", Handle: h.Guard.RequireActiveSession(h.putMyExternalLinks)},
		{Method: http.MethodPost, Path: "/api/v1/me/external-links/{linkId}/verify", Handle: h.Guard.RequireActiveSession(h.verifyExternalLink)},
		{Method: http.MethodPut, Path: "/api/v1/me/status", Handle: h.Guard.RequireActiveSession(h.putMyStatus)},
		{Method: http.MethodDelete, Path: "/api/v1/me/status", Handle: h.Guard.RequireSession(h.deleteMyStatus)},
		{Method: http.MethodPut, Path: "/api/v1/me/mood", Handle: h.Guard.RequireActiveSession(h.putMyMood)},
		{Method: http.MethodDelete, Path: "/api/v1/me/mood", Handle: h.Guard.RequireSession(h.deleteMyMood)},
		{Method: http.MethodPost, Path: "/api/v1/users/{uid}/visits", Handle: h.Guard.RequireSession(h.recordSpaceVisit)},
		{Method: http.MethodGet, Path: "/api/v1/me/space/visitors", Handle: h.Guard.RequireSession(h.listMyVisitors)},
		{Method: http.MethodDelete, Path: "/api/v1/me/space/visitors/{visitorUid}", Handle: h.Guard.RequireSession(h.deleteMyVisitor)},
		{Method: http.MethodDelete, Path: "/api/v1/me/space/visitors", Handle: h.Guard.RequireSession(h.clearMyVisitors)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "profiles"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "profiles.rate_limited", nil)
}

func (h Handlers) touchIPRegion(r *http.Request, accountID string) {
	if h.PeerExtractor == nil || h.GeoIP == nil || accountID == "" {
		return
	}
	addr, ok := h.PeerExtractor.ClientIP(r)
	if !ok {
		return
	}
	loc, found, err := h.GeoIP.LookupIP(r.Context(), addr, transport.AcceptedLocales(r.Context()))
	if err != nil || !found {
		return
	}
	region := loc.DisplayRegion()
	if loc.CountryCode == "" && region == "" {
		return
	}
	// Best-effort non-blocking projection; failure does not abort the caller's profile write.
	_ = h.Store.TouchActiveRegion(r.Context(), accountID, loc.CountryCode, region, clock.Now(h.Clock).UnixMilli())
}

func (h Handlers) getMe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	prof, settings, err := h.Store.GetMe(r.Context(), p.AccountID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, MeData{Profile: toProfileData(prof), Settings: toSettingsData(settings)})
}

func (h Handlers) patchMyProfile(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdateProfileRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch, errCode := buildProfilePatch(in, p.AccountID, clock.Now(h.Clock).UnixMilli(), true)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	saved, err := h.Store.UpdateProfile(r.Context(), p.AccountID, p.UID, patch)
	if errors.Is(err, api.ErrUsernameTaken) {
		h.writeErr(w, r, http.StatusConflict, "profiles.username_taken")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.touchIPRegion(r, p.AccountID)
	h.Responder.OK(w, r, toProfileData(saved))
}

func (h Handlers) getMySettings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	settings, err := h.Store.GetSettings(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toSettingsData(settings))
}

func (h Handlers) patchMySettings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdateSettingsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	fields, errCode := buildSettingsFields(in)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	saved, err := h.Store.UpdateSettings(r.Context(), p.AccountID, p.UID, fields, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toSettingsData(saved))
}

func (h Handlers) getPublicProfile(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	prof, err := h.Store.GetPublicProfile(r.Context(), uid, viewerID)
	switch {
	case err == nil:
		transport.ApplyIndexingHeaders(w.Header(), prof.DisallowSearchIndexing, prof.DisallowAICrawling)
		h.Responder.OK(w, r, toProfileData(prof))
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "profiles.blocked")
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
	}
}

func (h Handlers) checkUsername(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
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
	raw := r.URL.Query().Get("username")
	name := profile.NormalizeUsername(raw)
	if !profile.ValidUsername(name) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_username")
		return
	}
	var exclude string
	if viewer != nil {
		exclude = viewer.AccountID
	}
	avail, err := h.Names.NameAvailable(r.Context(), name, exclude)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, UsernameAvailabilityData{Username: name, Available: avail})
}

func (h Handlers) getOnboardingRecommendations(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	rec, err := h.Store.GetOnboardingRecommendations(r.Context(), viewerID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	creators := make([]RecommendedCreatorData, 0, len(rec.Creators))
	for _, c := range rec.Creators {
		row := RecommendedCreatorData{
			AccountID: c.AccountID,
			UID:       c.UID,
			Username:  c.Username,
			Nickname:  c.Nickname,
			Avatar:    c.Avatar,
			Signature: c.Signature,
		}
		if c.Badge != nil {
			row.Badge = &BadgeData{
				Tier:     c.Badge.Tier,
				Title:    c.Badge.Title,
				Category: c.Badge.Category,
			}
		}
		creators = append(creators, row)
	}
	tags := make([]RecommendedTagData, 0, len(rec.InterestTags))
	for _, t := range rec.InterestTags {
		tags = append(tags, RecommendedTagData{
			TagID:         t.TagID,
			DefaultLocale: t.DefaultLocale,
			DisplayName:   t.DisplayName,
		})
	}
	interestIDs := rec.InterestTagIDs
	if interestIDs == nil {
		interestIDs = []int64{}
	}
	h.Responder.OK(w, r, OnboardingRecommendationsData{
		OnboardingCompleted:   rec.OnboardingCompleted,
		OnboardingCompletedAt: formatMillis(rec.OnboardingCompletedAt),
		InterestTagIDs:        interestIDs,
		InterestTags:          tags,
		Creators:              creators,
	})
}

func (h Handlers) completeOnboarding(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in CompleteOnboardingRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.InterestTagIDs) > maxOnboardingTags || len(in.FollowUIDs) > maxOnboardingFollows {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	tagIDs := make([]int64, 0, len(in.InterestTagIDs))
	seenTags := make(map[int64]struct{}, len(in.InterestTagIDs))
	for _, tid := range in.InterestTagIDs {
		if tid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		if _, dup := seenTags[tid]; dup {
			continue
		}
		seenTags[tid] = struct{}{}
		tagIDs = append(tagIDs, tid)
	}
	followUIDs := make([]int64, 0, len(in.FollowUIDs))
	seenUIDs := make(map[int64]struct{}, len(in.FollowUIDs))
	for _, uid := range in.FollowUIDs {
		if uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
			return
		}
		if uid == p.UID {
			continue
		}
		if _, dup := seenUIDs[uid]; dup {
			continue
		}
		seenUIDs[uid] = struct{}{}
		followUIDs = append(followUIDs, uid)
	}
	res, err := h.Store.CompleteOnboarding(r.Context(), p.AccountID, p.UID, tagIDs, followUIDs, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, OnboardingResultData{
		InterestTagIDs:        res.InterestTagIDs,
		OnboardingCompleted:   res.OnboardingCompleted,
		OnboardingCompletedAt: formatMillis(res.OnboardingCompletedAt),
		FollowedCount:         res.FollowedCount,
	})
}

func (h Handlers) createBannerUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.banner_upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "profiles.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, "profile-banner", "image/*", bannerMaxBytes)
	if err != nil || grant.UploadURL == "" || grant.AssetKey == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.banner_upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, BannerUploadGrantData{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
	})
}

func (h Handlers) createAvatarUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.AvatarUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "avatars.signing_failed")
		return
	}
	subject := admission.VerifiedUUID(p.AccountID)
	if p.AccountID == "" && p.UID > 0 {
		subject = admission.VerifiedUID(p.UID)
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, subject)
	if !originOK || !allowed {
		if retryAfter < 1 {
			retryAfter = 1
		}
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "avatars.signing_denied", nil)
		return
	}
	defer release()
	url, key, err := h.AvatarUpload.AvatarUpload(r.Context(), p.UID)
	if err != nil || url == "" || key == "" {
		if err != nil {
			transport.ReportResult(r.Context(), transport.Failure(err))
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "avatars.signing_failed")
		return
	}
	transport.ReportResult(r.Context(), transport.Succeeded)
	h.Responder.Created(w, r, AvatarUploadGrantData{UploadURL: url, AssetKey: key})
}

func (h Handlers) putPinnedWorks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdatePinnedWorksRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Works) > maxPinnedWorks {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	refs := make([]api.FeaturedWorkRef, 0, len(in.Works))
	seen := make(map[string]struct{}, len(in.Works))
	for _, item := range in.Works {
		kind := strings.TrimSpace(item.Kind)
		targetID := strings.TrimSpace(item.TargetID)
		if (kind != "video" && kind != "moment" && kind != "article") || targetID == "" || utf8.RuneCountInString(targetID) > 128 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		key := kind + ":" + targetID
		if _, dup := seen[key]; dup {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		seen[key] = struct{}{}
		refs = append(refs, api.FeaturedWorkRef{Kind: kind, TargetID: targetID})
	}
	cards, err := h.Store.SetPinnedWorks(r.Context(), p.AccountID, p.UID, refs, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		out := make([]FeaturedWorkData, 0, len(cards))
		for _, c := range cards {
			out = append(out, toFeaturedWorkData(c))
		}
		h.Responder.OK(w, r, out)
	case errors.Is(err, api.ErrWorkNotFound):
		h.writeErr(w, r, http.StatusNotFound, "profiles.work_not_found")
	case errors.Is(err, api.ErrWorkNotOwned):
		h.writeErr(w, r, http.StatusForbidden, "profiles.work_not_owned")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
	}
}

func (h Handlers) getMyExternalLinks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	links, err := h.Store.GetExternalLinks(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	out := make([]ExternalLinkOwnerData, 0, len(links))
	for _, l := range links {
		out = append(out, toExternalLinkOwnerData(l))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) putMyExternalLinks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdateExternalLinksRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Links) > maxExternalLinks {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	parsed := make([]api.ExternalLinkInput, 0, len(in.Links))
	for _, item := range in.Links {
		label := strings.TrimSpace(item.Label)
		rawURL := strings.TrimSpace(item.URL)
		method := strings.TrimSpace(item.VerifyMethod)
		if label == "" || utf8.RuneCountInString(label) > 64 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		u, err := extlink.ValidateHTTPSURL(rawURL)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		if method != "" && method != extlink.MethodDNSTXT && method != extlink.MethodRelMe {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		parsed = append(parsed, api.ExternalLinkInput{
			LinkID:       strings.TrimSpace(item.LinkID),
			Label:        label,
			URL:          u.String(),
			VerifyMethod: method,
		})
	}
	saved, err := h.Store.PutExternalLinks(r.Context(), p.AccountID, p.UID, parsed, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	out := make([]ExternalLinkOwnerData, 0, len(saved))
	for _, l := range saved {
		out = append(out, toExternalLinkOwnerData(l))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) verifyExternalLink(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	linkID := strings.TrimSpace(r.PathValue("linkId"))
	if linkID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var req VerifyExternalLinkRequest
	if r.Body != nil {
		body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			h.writeErr(w, r, http.StatusBadRequest, "profiles.invalid_input")
			return
		}
		if len(strings.TrimSpace(string(body))) > 0 {
			dec := json.NewDecoder(strings.NewReader(string(body)))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&req); err != nil {
				h.writeErr(w, r, http.StatusBadRequest, "profiles.invalid_input")
				return
			}
		}
	}
	method := strings.TrimSpace(req.VerifyMethod)
	if method != "" && method != extlink.MethodDNSTXT && method != extlink.MethodRelMe {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}

	now := clock.Now(h.Clock).UnixMilli()
	link, err := h.Store.MarkExternalLinkPending(r.Context(), p.AccountID, linkID, method, now)
	if errors.Is(err, api.ErrExternalLinkNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "profiles.external_link_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	effectiveMethod := link.VerifyMethod
	if effectiveMethod == "" {
		effectiveMethod = extlink.MethodRelMe
	}

	if h.Jobs != nil {
		payload, mErr := json.Marshal(struct {
			AccountID string `json:"accountId"`
			UID       int64  `json:"uid"`
			LinkID    string `json:"linkId"`
			Method    string `json:"method"`
		}{
			AccountID: p.AccountID,
			UID:       p.UID,
			LinkID:    linkID,
			Method:    effectiveMethod,
		})
		if mErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
			return
		}
		jobID, qErr := h.Jobs.Enqueue(r.Context(), jobs.Request{
			Queue:       jobs.QueueGeneral,
			Kind:        jobKindVerifyExtLink,
			DedupeKey:   "extlink:" + p.AccountID + ":" + linkID,
			Payload:     payload,
			MaxAttempts: 3,
		})
		if qErr != nil && !errors.Is(qErr, jobs.ErrDuplicateJob) {
			h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
			return
		}
		h.Responder.OK(w, r, VerifyExternalLinkResponse{
			Link:   toExternalLinkOwnerData(link),
			Queued: true,
			JobID:  jobID,
		})
		return
	}

	// Execute inline when durable background job enqueuer is not wired.
	username := ""
	if prof, _, gErr := h.Store.GetMe(r.Context(), p.AccountID); gErr == nil {
		username = prof.Username
	}
	verifier := extlink.Verifier{
		Resolver:      h.DNSResolver,
		HTTPClient:    h.SafeHTTP,
		ServerRootURL: h.ServerRootURL,
	}
	ok, vErr := verifier.Verify(r.Context(), effectiveMethod, link.URL, link.VerifyToken, p.UID, username)
	status := extlink.StatusFailed
	if vErr == nil && ok {
		status = extlink.StatusVerified
	}
	updated, uErr := h.Store.UpdateExternalLinkVerification(r.Context(), p.AccountID, linkID, effectiveMethod, status, clock.Now(h.Clock).UnixMilli())
	if uErr != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, VerifyExternalLinkResponse{
		Link:   toExternalLinkOwnerData(updated),
		Queued: false,
	})
}

func (h Handlers) putMyStatus(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdateStatusRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	code := strings.TrimSpace(in.Code)
	label := strings.TrimSpace(in.Label)
	emoji := strings.TrimSpace(in.Emoji)
	switch code {
	case "online", "away", "busy", "invisible", "custom":
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	if utf8.RuneCountInString(label) > 40 || utf8.RuneCountInString(emoji) > 16 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	saved, err := h.Store.SetOnlineStatus(r.Context(), p.AccountID, p.UID, api.OnlineStatus{
		Code:  code,
		Label: label,
		Emoji: emoji,
	}, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.touchIPRegion(r, p.AccountID)
	h.Responder.OK(w, r, OnlineStatusData{Code: saved.Code, Label: saved.Label, Emoji: saved.Emoji})
}

func (h Handlers) deleteMyStatus(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if err := h.Store.ClearOnlineStatus(r.Context(), p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli()); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) putMyMood(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	var in UpdateMoodRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	emoji := strings.TrimSpace(in.Emoji)
	if text == "" || utf8.RuneCountInString(text) > 100 || utf8.RuneCountInString(emoji) > 16 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	ttlHours := in.TTLHours
	if ttlHours == 0 {
		ttlHours = 24
	}
	if ttlHours < 1 || ttlHours > 168 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
		return
	}
	nowTime := clock.Now(h.Clock)
	expiresAt := nowTime.Add(time.Duration(ttlHours) * time.Hour).UnixMilli()
	saved, err := h.Store.SetMood(r.Context(), p.AccountID, p.UID, api.Mood{
		Text:      text,
		Emoji:     emoji,
		ExpiresAt: expiresAt,
	}, nowTime.UnixMilli())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.touchIPRegion(r, p.AccountID)
	h.Responder.OK(w, r, MoodData{Text: saved.Text, Emoji: saved.Emoji, ExpiresAt: formatMillis(saved.ExpiresAt)})
}

func (h Handlers) deleteMyMood(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if err := h.Store.ClearMood(r.Context(), p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli()); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) recordSpaceVisit(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	err = h.Store.RecordVisit(r.Context(), uid, p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "profiles.blocked")
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
	}
}

func (h Handlers) listMyVisitors(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_pagination", errs...)
		return
	}
	rows, total, invisible, err := h.Store.ListMyVisitors(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	items := make([]VisitorData, 0, len(rows))
	for _, row := range rows {
		items = append(items, VisitorData{
			AccountID: row.AccountID,
			UID:       row.UID,
			Username:  row.Username,
			Nickname:  row.Nickname,
			Avatar:    row.Avatar,
			Signature: row.Signature,
			VisitedAt: formatMillis(row.VisitedAt),
		})
	}
	h.Responder.OK(w, r, VisitorsListData{
		Items:          items,
		InvisibleVisit: invisible,
	}, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) deleteMyVisitor(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	visitorUID, err := strconv.ParseInt(r.PathValue("visitorUid"), 10, 64)
	if err != nil || visitorUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if err := h.Store.DeleteMyVisitor(r.Context(), p.AccountID, visitorUID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) clearMyVisitors(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if err := h.Store.ClearMyVisitors(r.Context(), p.AccountID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminListUsers(blockedOnly bool) func(http.ResponseWriter, *http.Request, access.Principal) {
	return func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"uid", "updatedAt"}, "uid", "asc")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_pagination", errs...)
			return
		}
		rawSearch := strings.TrimSpace(r.URL.Query().Get("q"))
		if rawSearch == "" {
			rawSearch = strings.TrimSpace(r.URL.Query().Get("query"))
		}
		if utf8.RuneCountInString(rawSearch) > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		rawStatus := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
		switch rawStatus {
		case "", "normal", "muted", "banned", "deactivating", "memorialized", "pending_review":
		default:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
		q := api.AdminUsersQuery{
			Page:        pg.Page,
			PageSize:    pg.PageSize,
			SortBy:      pg.SortBy,
			SortOrder:   pg.SortOrder,
			Query:       rawSearch,
			Status:      rawStatus,
			PendingOnly: r.URL.Query().Get("pendingOnly") == "true",
			BlockedOnly: blockedOnly,
		}
		if rawUID := strings.TrimSpace(r.URL.Query().Get("uid")); rawUID != "" {
			uid, err := strconv.ParseInt(rawUID, 10, 64)
			if err != nil || uid <= 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
				return
			}
			q.UID = &uid
		}
		rows, total, err := h.Store.AdminListUsers(r.Context(), q)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
			return
		}
		out := make([]ProfileData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toProfileData(row))
		}
		h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
			Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
		}})
	}
}

func (h Handlers) checkGovernance(w http.ResponseWriter, r *http.Request, actorID string, uid int64, action string, auditAction audit.Action) bool {
	if h.Governance == nil {
		return true
	}
	violation, err := h.Governance.CheckTargetAction(r.Context(), actorID, uid, action)
	if err != nil {
		audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditAction,
			Actor:   audit.UUID(actorID),
			Object:  audit.Ref("user", strconv.FormatInt(uid, 10)),
			Outcome: audit.Failed,
		})
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return false
	}
	if violation == "" {
		return true
	}
	audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditAction,
		Actor:   audit.UUID(actorID),
		Object:  audit.Ref("user", strconv.FormatInt(uid, 10)),
		Outcome: audit.Denied,
	})
	switch violation {
	case "self_action_forbidden":
		h.writeErr(w, r, http.StatusConflict, "profiles.self_action_forbidden")
	case "privilege_hierarchy_denied":
		h.writeErr(w, r, http.StatusForbidden, "profiles.privilege_hierarchy_denied")
	case "admin_role_unassign_required":
		h.writeErr(w, r, http.StatusConflict, "profiles.admin_role_unassign_required")
	default:
		h.writeErr(w, r, http.StatusConflict, "profiles.self_action_forbidden")
	}
	return false
}

func (h Handlers) adminPatchProfile(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	var in UpdateProfileRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch, errCode := buildProfilePatch(in, p.AccountID, clock.Now(h.Clock).UnixMilli(), false)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	if !h.checkGovernance(w, r, p.AccountID, uid, "profile_edit", audit.Define("profiles.admin.edit")) {
		return
	}
	if h.Accounts == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	saved, err := h.Store.UpdateProfile(r.Context(), acc.AccountID, acc.UID, patch)
	event := audit.Event{Action: audit.Define("profiles.admin.edit"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("account", acc.AccountID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrUsernameTaken) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "profiles.username_taken")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, toProfileData(saved))
}

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	err = h.Store.AdminApproveProfile(r.Context(), uid, p.AccountID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("profiles.admin.approve"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("user", strconv.FormatInt(uid, 10)), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, map[string]any{"uid": uid, "approved": true})
}

func (h Handlers) adminReject(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	var in AdminProfileModerationRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
		if utf8.RuneCountInString(strings.TrimSpace(in.Reason)) > 300 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
	}
	err = h.Store.AdminRejectProfile(r.Context(), uid, p.AccountID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("profiles.admin.reject"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("user", strconv.FormatInt(uid, 10)), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, map[string]any{"uid": uid, "rejected": true})
}

func (h Handlers) adminClear(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_uid")
		return
	}
	var in AdminProfileModerationRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
		if utf8.RuneCountInString(strings.TrimSpace(in.Reason)) > 300 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "profiles.invalid_input")
			return
		}
	}
	if !h.checkGovernance(w, r, p.AccountID, uid, "profile_clear", audit.Define("profiles.admin.clear")) {
		return
	}
	err = h.Store.AdminClearProfile(r.Context(), uid, p.AccountID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("profiles.admin.clear"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("user", strconv.FormatInt(uid, 10)), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "profiles.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "profiles.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, map[string]any{"uid": uid, "cleared": true})
}

func validBannerCrop(c BannerCropData) bool {
	if math.IsNaN(c.FocusX) || math.IsInf(c.FocusX, 0) ||
		math.IsNaN(c.FocusY) || math.IsInf(c.FocusY, 0) ||
		math.IsNaN(c.Zoom) || math.IsInf(c.Zoom, 0) {
		return false
	}
	return c.FocusX >= 0 && c.FocusX <= 1 && c.FocusY >= 0 && c.FocusY <= 1 && c.Zoom >= 1 && c.Zoom <= 4
}

func buildProfilePatch(in UpdateProfileRequest, editorID string, now int64, markPending bool) (api.ProfilePatch, string) {
	patch := api.ProfilePatch{EditorID: editorID, EditedAt: now}
	if markPending {
		pending := true
		patch.PendingReview = &pending
	}
	if in.Username.Set {
		if in.Username.Null {
			return patch, "profiles.invalid_username"
		}
		norm := profile.NormalizeUsername(in.Username.Value)
		if !profile.ValidUsername(norm) {
			return patch, "profiles.invalid_username"
		}
		patch.Username = &norm
	}
	if in.Nickname.Set {
		v := ""
		if !in.Nickname.Null {
			v = strings.TrimSpace(in.Nickname.Value)
			if utf8.RuneCountInString(v) > 40 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Nickname = &v
	}
	if in.Avatar.Set {
		v := ""
		if !in.Avatar.Null {
			v = strings.TrimSpace(in.Avatar.Value)
			if utf8.RuneCountInString(v) > 256 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Avatar = &v
	}
	if in.BannerImage.Set {
		v := ""
		if !in.BannerImage.Null {
			v = strings.TrimSpace(in.BannerImage.Value)
			if utf8.RuneCountInString(v) > 256 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.BannerImage = &v
	}
	if in.BannerCrop.Set {
		if in.BannerCrop.Null {
			patch.ClearBannerCrop = true
		} else {
			if !validBannerCrop(in.BannerCrop.Value) {
				return patch, "profiles.invalid_input"
			}
			crop := api.BannerCrop{
				FocusX: in.BannerCrop.Value.FocusX,
				FocusY: in.BannerCrop.Value.FocusY,
				Zoom:   in.BannerCrop.Value.Zoom,
			}
			patch.BannerCrop = &crop
		}
	}
	if in.Signature.Set {
		v := ""
		if !in.Signature.Null {
			v = strings.TrimSpace(in.Signature.Value)
			if utf8.RuneCountInString(v) > 300 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Signature = &v
	}
	if in.Gender.Set {
		v := ""
		if !in.Gender.Null {
			v = strings.TrimSpace(in.Gender.Value)
			if utf8.RuneCountInString(v) > 32 {
				return patch, "profiles.invalid_input"
			}
		}
		patch.Gender = &v
	}
	if in.Birthday.Set {
		v := ""
		if !in.Birthday.Null {
			v = strings.TrimSpace(in.Birthday.Value)
			if v != "" {
				if _, err := time.Parse("2006-01-02", v); err != nil {
					return patch, "profiles.invalid_input"
				}
			}
		}
		patch.Birthday = &v
	}
	return patch, ""
}

func validVisibilityValue(v string) bool {
	return v == "" || v == "public" || v == "followers" || v == "private"
}

func buildSettingsFields(in UpdateSettingsRequest) (map[string]any, string) {
	fields := map[string]any{}
	if in.Locale.Set {
		if in.Locale.Null || !expression.IsCanonicalBCP47(strings.TrimSpace(in.Locale.Value)) {
			return nil, "profiles.invalid_locale"
		}
		fields["locale"] = strings.TrimSpace(in.Locale.Value)
	}
	if in.Timezone.Set {
		tz := strings.TrimSpace(in.Timezone.Value)
		if in.Timezone.Null || tz == "" {
			return nil, "profiles.invalid_timezone"
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, "profiles.invalid_timezone"
		}
		fields["timezone"] = tz
	}
	if in.UnitSystem.Set {
		u := strings.TrimSpace(in.UnitSystem.Value)
		if in.UnitSystem.Null || (u != "metric" && u != "imperial") {
			return nil, "profiles.invalid_unit_system"
		}
		fields["unitSystem"] = u
	}
	if in.ReducedMotion.Set && !in.ReducedMotion.Null {
		fields["reducedMotion"] = in.ReducedMotion.Value
	}
	if in.ThemeType.Set {
		t := strings.TrimSpace(in.ThemeType.Value)
		if in.ThemeType.Null || (t != "system" && t != "light" && t != "dark") {
			return nil, "profiles.invalid_input"
		}
		fields["themeType"] = t
	}
	if in.ThemeColor.Set && !in.ThemeColor.Null {
		fields["themeColor"] = strings.TrimSpace(in.ThemeColor.Value)
	}
	if in.ThemeColorCustom.Set && !in.ThemeColorCustom.Null {
		fields["themeColorCustom"] = strings.TrimSpace(in.ThemeColorCustom.Value)
	}
	if in.Wallpaper.Set && !in.Wallpaper.Null {
		fields["wallpaper"] = strings.TrimSpace(in.Wallpaper.Value)
	}
	setBool := func(opt transport.Optional[bool], key string) {
		if opt.Set && !opt.Null {
			fields[key] = opt.Value
		}
	}
	setBool(in.ColoredSidebar, "coloredSidebar")
	setBool(in.DataSaverMode, "dataSaverMode")
	setBool(in.NoSearchRecommendations, "noSearchRecommendations")
	setBool(in.NoRelatedVideos, "noRelatedVideos")
	setBool(in.NoRecentSearch, "noRecentSearch")
	setBool(in.NoViewHistory, "noViewHistory")
	setBool(in.OpenInNewWindow, "openInNewWindow")
	setBool(in.DevMode, "devMode")
	setBool(in.SharpAppearanceMode, "sharpAppearanceMode")
	setBool(in.FlatAppearanceMode, "flatAppearanceMode")
	setBool(in.ShowCSSDoodle, "showCssDoodle")

	if in.Privacy.Set {
		if in.Privacy.Null {
			return nil, "profiles.invalid_input"
		}
		priv := in.Privacy.Value
		setVis := func(opt transport.Optional[string], field string) bool {
			if !opt.Set {
				return true
			}
			if opt.Null {
				return false
			}
			v := strings.TrimSpace(opt.Value)
			if !validVisibilityValue(v) {
				return false
			}
			fields["privacy."+field] = v
			return true
		}
		if !setVis(priv.Favorites, "favorites") ||
			!setVis(priv.Following, "following") ||
			!setVis(priv.Followers, "followers") ||
			!setVis(priv.Likes, "likes") ||
			!setVis(priv.Coins, "coins") ||
			!setVis(priv.History, "history") ||
			!setVis(priv.LinkedAccounts, "linkedAccounts") ||
			!setVis(priv.Website, "website") ||
			!setVis(priv.ShowRecentVisitors, "showRecentVisitors") {
			return nil, "profiles.invalid_input"
		}
		if priv.TimelineRange.Set {
			if priv.TimelineRange.Null {
				return nil, "profiles.invalid_input"
			}
			v := strings.TrimSpace(priv.TimelineRange.Value)
			if v != "all" && v != "6m" && v != "3d" {
				return nil, "profiles.invalid_input"
			}
			fields["privacy.timelineRange"] = v
		}
		setInteractionPolicy := func(opt transport.Optional[string], field string) bool {
			if !opt.Set {
				return true
			}
			if opt.Null {
				return false
			}
			v := strings.TrimSpace(opt.Value)
			if v != "everyone" && v != "followers" && v != "mutual" && v != "none" {
				return false
			}
			fields["privacy."+field] = v
			return true
		}
		if !setInteractionPolicy(priv.AllowDirectMessage, "allowDirectMessage") ||
			!setInteractionPolicy(priv.AllowMention, "allowMention") {
			return nil, "profiles.invalid_input"
		}
		if priv.DefaultOriginalImageDownload.Set {
			if priv.DefaultOriginalImageDownload.Null {
				return nil, "profiles.invalid_input"
			}
			v := strings.TrimSpace(priv.DefaultOriginalImageDownload.Value)
			if v != "allow" && v != "followers" && v != "deny" {
				return nil, "profiles.invalid_input"
			}
			fields["privacy.defaultOriginalImageDownload"] = v
		}
		setBool(priv.DefaultWatermarkEnabled, "privacy.defaultWatermarkEnabled")
		if priv.WatermarkText.Set {
			v := ""
			if !priv.WatermarkText.Null {
				v = strings.TrimSpace(priv.WatermarkText.Value)
				if utf8.RuneCountInString(v) > 64 {
					return nil, "profiles.invalid_input"
				}
			}
			fields["privacy.watermarkText"] = v
		}
		setBool(priv.DisallowSearchIndexing, "privacy.disallowSearchIndexing")
		setBool(priv.DisallowAICrawling, "privacy.disallowAICrawling")
		setBool(priv.InvisibleVisit, "privacy.invisibleVisit")
	}
	return fields, ""
}
