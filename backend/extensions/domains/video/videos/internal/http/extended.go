package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/heatmap"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/locales"
)

type shortsCursor struct {
	UploadedAt int64 `json:"u"`
	VideoID    int64 `json:"i"`
}

// ExtendedHandlers owns the Wave 3A & Wave 4 routes (draft submit, scheduling,
// password unlock, shorts/stories feeds, multi-creator collaborations, and part chapters).
type ExtendedHandlers struct {
	Store        api.Store
	Profiles     ProfileCards
	Accounts     AccountDirectory
	Privacy      InteractionPrivacyReader
	Blocking     ContentPolicy
	Relations    BlockRelations
	Following    Following
	Entitlements entitlement.Evaluator
	Disclosures  DisclosureReader
	Guard        Guard
	Responder    transport.Responder
	Admission    admission.Policy
	Clock        clock.Source
}

func (h ExtendedHandlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoUuid}/submit", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.submitDraft)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoUuid}/schedule", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.scheduleVideo)},
		{Method: http.MethodDelete, Path: "/api/v1/videos/{videoUuid}/schedule", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.cancelSchedule)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/unlock", Handle: h.Guard.Optional(h.unlockVideo)},
		{Method: http.MethodGet, Path: "/api/v1/shorts", PATScope: "videos:read", Handle: h.Guard.Optional(h.listShorts)},
		{Method: http.MethodGet, Path: "/api/v1/stories", PATScope: "videos:read", Handle: h.Guard.Optional(h.listStories)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/stories", PATScope: "videos:read", Handle: h.Guard.Optional(h.listUserStories)},
		{Method: http.MethodGet, Path: "/api/v1/me/stories/archive", PATScope: "videos:read", Handle: h.Guard.RequireSession(h.listMyArchivedStories)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoUuid}/collaborators", Handle: h.Guard.RequireActiveSession(h.inviteCollaborator)},
		{Method: http.MethodDelete, Path: "/api/v1/videos/{videoUuid}/collaborators/{uid}", Handle: h.Guard.RequireActiveSession(h.removeCollaborator)},
		{Method: http.MethodGet, Path: "/api/v1/me/video-collaborations", PATScope: "videos:read", Handle: h.Guard.RequireSession(h.listMyCollaborations)},
		{Method: http.MethodPost, Path: "/api/v1/me/video-collaborations/{videoUuid}/accept", Handle: h.Guard.RequireActiveSession(h.respondCollaboration(true))},
		{Method: http.MethodPost, Path: "/api/v1/me/video-collaborations/{videoUuid}/decline", Handle: h.Guard.RequireActiveSession(h.respondCollaboration(false))},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/parts/{partId}/chapters", PATScope: "videos:read", Handle: h.Guard.Optional(h.getPartChapters)},
		{Method: http.MethodPut, Path: "/api/v1/videos/{videoRef}/parts/{partId}/chapters", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.putPartChapters)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "videos"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h ExtendedHandlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h ExtendedHandlers) submitDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	saved, err := h.Store.SubmitDraft(r.Context(), vidUUID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toVideoData(saved, nil))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	case errors.Is(err, api.ErrInvalidState):
		h.writeErr(w, r, http.StatusConflict, "videos.invalid_state")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h ExtendedHandlers) scheduleVideo(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in ScheduleVideoRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	nowTime := clock.Now(h.Clock)
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(in.ScheduledPublishAt))
	if err != nil || !parsed.After(nowTime) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	saved, err := h.Store.SchedulePublish(r.Context(), vidUUID, p.AccountID, parsed.UnixMilli(), nowTime.UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toVideoData(saved, nil))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	case errors.Is(err, api.ErrAlreadyPublished):
		h.writeErr(w, r, http.StatusConflict, "videos.already_published")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h ExtendedHandlers) cancelSchedule(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	saved, err := h.Store.CancelSchedule(r.Context(), vidUUID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toVideoData(saved, nil))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	case errors.Is(err, api.ErrAlreadyPublished):
		h.writeErr(w, r, http.StatusConflict, "videos.already_published")
	case errors.Is(err, api.ErrInvalidState):
		h.writeErr(w, r, http.StatusConflict, "videos.invalid_state")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h ExtendedHandlers) unlockVideo(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var subject admission.Subject
	if viewer != nil {
		subject = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, subject)
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	var in UnlockVideoRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.Password == "" || len(in.Password) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	res, err := h.Store.UnlockWithPassword(r.Context(), ref, in.Password, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, UnlockVideoData{
			AccessToken: res.AccessToken,
			ExpiresAt:   formatMillis(res.ExpiresAt),
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrInvalidState):
		h.writeErr(w, r, http.StatusConflict, "videos.invalid_state")
	case errors.Is(err, api.ErrInvalidPassword):
		h.writeErr(w, r, http.StatusForbidden, "videos.invalid_password")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h ExtendedHandlers) collectViewerBlockRules(ctx context.Context, viewer *access.Principal) ([]string, []int64, func(string) bool) {
	if viewer == nil || h.Blocking == nil {
		return nil, nil, nil
	}
	var blockedAuthors []string
	var blockedTags []int64
	if rules, err := h.Blocking.ForAccount(ctx, viewer.AccountID); err == nil {
		for _, a := range rules.Authors {
			if a != nil && *a != "" {
				blockedAuthors = append(blockedAuthors, *a)
			}
		}
		for _, tid := range rules.Tags {
			if !math.IsNaN(tid) && !math.IsInf(tid, 0) && tid > 0 && tid == math.Trunc(tid) {
				blockedTags = append(blockedTags, int64(tid))
			}
		}
	}
	textMatch, _ := h.Blocking.TextFilter(ctx, viewer.AccountID)
	return blockedAuthors, blockedTags, textMatch
}

func (h ExtendedHandlers) listShorts(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	cp, errs := transport.ParseCursorPage(r.URL.Query(), 20, 50)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	q := api.ShortsCursorQuery{Limit: cp.Limit}
	if h.Guard != nil {
		decision, allowed := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
		if !allowed {
			return
		}
		q.YouthOnly = decision.YouthOnly
	}
	if cp.Cursor != "" {
		var cur shortsCursor
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination")
			return
		}
		q.HasCursor = true
		q.BeforeUploadedAt = cur.UploadedAt
		q.BeforeVideoID = cur.VideoID
	}
	blockedAuthors, blockedTags, textMatch := h.collectViewerBlockRules(r.Context(), viewer)
	q.BlockedAuthors = blockedAuthors
	q.BlockedTags = blockedTags

	rows, hasMore, err := h.Store.ListShortsCursor(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	var nextCursor string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextCursor, _ = transport.EncodeCursor(shortsCursor{UploadedAt: last.UploadedAt, VideoID: last.VideoID})
	}
	filtered := filterVideosText(rows, textMatch)
	out := hydrateVideoList(r.Context(), filtered, h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		PageSize: cp.Limit, NextCursor: nextCursor, HasMore: hasMore,
	}})
}

func (h ExtendedHandlers) listStories(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	q := api.StoriesQuery{Now: clock.Now(h.Clock).UnixMilli(), Page: pg.Page, PageSize: pg.PageSize}
	if h.Guard != nil {
		decision, allowed := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
		if !allowed {
			return
		}
		q.YouthOnly = decision.YouthOnly
	}
	blockedAuthors, blockedTags, textMatch := h.collectViewerBlockRules(r.Context(), viewer)
	q.BlockedAuthors = blockedAuthors
	q.BlockedTags = blockedTags

	rows, total, err := h.Store.ListActiveStories(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := hydrateVideoList(r.Context(), filterVideosText(rows, textMatch), h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h ExtendedHandlers) listUserStories(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	q := api.StoriesQuery{AuthorUID: &uid, Now: clock.Now(h.Clock).UnixMilli(), Page: pg.Page, PageSize: pg.PageSize}
	if h.Guard != nil {
		decision, allowed := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
		if !allowed {
			return
		}
		q.YouthOnly = decision.YouthOnly
	}
	authorAccountID := h.resolveAccountIDByUID(r.Context(), uid)
	q.AuthorAccountID = authorAccountID
	if viewer != nil && (viewer.UID == uid || (authorAccountID != "" && viewer.AccountID == authorAccountID)) {
		q.IncludePrivate = true
		w.Header().Set("Cache-Control", "no-store")
	} else if viewer != nil && authorAccountID != "" && h.Following != nil {
		if ok, fErr := h.Following.IsFollowing(r.Context(), viewer.AccountID, authorAccountID); fErr == nil && ok {
			q.IncludeFollow = true
			w.Header().Set("Cache-Control", "no-store")
		}
	}
	if h.Privacy != nil && authorAccountID != "" {
		if priv, pErr := h.Privacy.InteractionPrivacy(r.Context(), authorAccountID); pErr == nil {
			transport.ApplyIndexingHeaders(w.Header(), priv.DisallowSearchIndexing, priv.DisallowAICrawling)
		}
	}
	rows, total, err := h.Store.ListActiveStories(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := hydrateVideoList(r.Context(), rows, h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h ExtendedHandlers) listMyArchivedStories(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListMyArchivedStories(r.Context(), p.AccountID, clock.Now(h.Clock).UnixMilli(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := hydrateVideoList(r.Context(), rows, h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h ExtendedHandlers) resolveAccountIDByUID(ctx context.Context, uid int64) string {
	if h.Accounts != nil {
		if acc, ok, err := h.Accounts.ByUID(ctx, uid); err == nil && ok && acc.AccountID != "" {
			return acc.AccountID
		}
	}
	if h.Profiles != nil {
		if cards, err := h.Profiles.BatchByUIDs(ctx, []int64{uid}); err == nil {
			if c, ok := cards[uid]; ok && c.AccountID != "" {
				return c.AccountID
			}
		}
	}
	return ""
}

func (h ExtendedHandlers) isAdminAccount(ctx context.Context, accountID string) bool {
	if h.Accounts == nil || accountID == "" {
		return false
	}
	acc, ok, err := h.Accounts.ByAccountID(ctx, accountID)
	if err != nil || !ok {
		return false
	}
	for _, role := range acc.Roles {
		switch strings.ToLower(strings.TrimSpace(role)) {
		case "admin", "administrator", "moderator":
			return true
		}
	}
	return false
}

func (h ExtendedHandlers) inviteCollaborator(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in InviteCollaboratorRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	role := strings.TrimSpace(in.Role)
	if in.UID <= 0 || in.UID == p.UID || role == "" || utf8.RuneCountInString(role) > 40 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	targetAccountID := h.resolveAccountIDByUID(r.Context(), in.UID)
	if targetAccountID == "" {
		h.writeErr(w, r, http.StatusNotFound, "videos.collaborator_not_found")
		return
	}
	if h.Relations != nil {
		blocked, byOther, _, bErr := h.Relations.BlockRelations(r.Context(), p.AccountID, targetAccountID, in.UID)
		if bErr == nil && (blocked || byOther) {
			h.writeErr(w, r, http.StatusForbidden, "videos.blocked")
			return
		}
	}
	updated, err := h.Store.InviteCollaborator(r.Context(), api.InviteCollaboratorInput{
		VideoUUID:       vidUUID,
		OwnerAccountID:  p.AccountID,
		TargetAccountID: targetAccountID,
		TargetUID:       in.UID,
		Role:            role,
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.Created(w, r, hydrateVideoList(r.Context(), []api.Video{updated}, h.Profiles, h.Disclosures)[0])
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	case errors.Is(err, api.ErrCollaboratorLimit):
		h.writeErr(w, r, http.StatusConflict, "videos.collaborator_limit")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h ExtendedHandlers) removeCollaborator(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	targetUID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if vidUUID == "" || err != nil || targetUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	_, err = h.Store.RemoveCollaborator(r.Context(), vidUUID, p.AccountID, targetUID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrCollaboratorNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.collaborator_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h ExtendedHandlers) listMyCollaborations(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = "all"
	}
	switch status {
	case "all", api.CollaboratorPending, api.CollaboratorAccepted, api.CollaboratorDeclined, api.CollaboratorRevoked:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	entries, total, err := h.Store.ListMyCollaborations(r.Context(), p.AccountID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	videos := make([]api.Video, 0, len(entries))
	for _, e := range entries {
		videos = append(videos, e.Video)
	}
	hydrated := hydrateVideoList(r.Context(), videos, h.Profiles, h.Disclosures)
	out := make([]CollaborationItemData, 0, len(entries))
	for i, e := range entries {
		out = append(out, CollaborationItemData{
			Video: hydrated[i],
			Collaborator: CollaboratorData{
				UID:         e.Collaborator.UID,
				Role:        e.Collaborator.Role,
				Status:      e.Collaborator.Status,
				InvitedAt:   formatMillis(e.Collaborator.InvitedAt),
				RespondedAt: formatMillis(e.Collaborator.RespondedAt),
			},
		})
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h ExtendedHandlers) respondCollaboration(accept bool) func(http.ResponseWriter, *http.Request, access.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
		if vidUUID == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
			return
		}
		release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
		if !allowed {
			transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
			return
		}
		defer release()

		updated, err := h.Store.RespondCollaboration(r.Context(), vidUUID, p.AccountID, p.UID, accept, clock.Now(h.Clock).UnixMilli())
		switch {
		case err == nil:
			h.Responder.OK(w, r, hydrateVideoList(r.Context(), []api.Video{updated}, h.Profiles, h.Disclosures)[0])
		case errors.Is(err, api.ErrNotFound):
			h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		case errors.Is(err, api.ErrCollaboratorNotFound):
			h.writeErr(w, r, http.StatusNotFound, "videos.collaborator_not_found")
		case errors.Is(err, api.ErrInvalidState):
			h.writeErr(w, r, http.StatusConflict, "videos.invalid_state")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		}
	}
}

func (h ExtendedHandlers) getPartChapters(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("partId")))
	if ref == "" || err != nil || partID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	v, err := h.Store.GetByRef(r.Context(), ref, false)
	if errors.Is(err, api.ErrNotFound) && viewer != nil {
		draft, dErr := h.Store.GetByRef(r.Context(), ref, true)
		if dErr == nil && isOwnerOrCoCreator(draft, viewer) {
			v, err = draft, nil
		}
	}
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	if !checkViewerVideoAccess(w, r, v, viewer, h.Store, h.Following, h.Entitlements, h.Guard, h.Responder, h.Clock) {
		return
	}
	for _, part := range v.Parts {
		if part.PartID == partID {
			chs := toChapterDTOs(part.Chapters)
			if chs == nil {
				chs = []ChapterDTO{}
			}
			dur := part.Duration
			if dur <= 0 {
				dur = v.Duration
			}
			h.Responder.OK(w, r, PartChaptersData{
				VideoUUID: v.VideoUUID,
				PartID:    part.PartID,
				Duration:  dur,
				Chapters:  chs,
				Segments:  toPartSegmentsDTO(part.Segments),
			})
			return
		}
	}
	h.writeErr(w, r, http.StatusNotFound, "videos.part_not_found")
}

func (h ExtendedHandlers) putPartChapters(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("partId")))
	if ref == "" || err != nil || partID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in UpdatePartChaptersRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	chapters := make([]api.Chapter, 0, len(in.Chapters))
	for _, ch := range in.Chapters {
		chapters = append(chapters, api.Chapter{
			Title:        ch.Title,
			StartSeconds: ch.StartSeconds,
			EndSeconds:   ch.EndSeconds,
		})
	}
	var seg *api.PartSegments
	if in.Segments != nil {
		seg = &api.PartSegments{
			IntroStartSeconds: in.Segments.IntroStartSeconds,
			IntroEndSeconds:   in.Segments.IntroEndSeconds,
			OutroStartSeconds: in.Segments.OutroStartSeconds,
			OutroEndSeconds:   in.Segments.OutroEndSeconds,
		}
	}
	updated, err := h.Store.UpdatePartChapters(r.Context(), api.UpdatePartChaptersInput{
		VideoRef:       ref,
		PartID:         partID,
		ActorAccountID: p.AccountID,
		IsAdmin:        p.AuthMethod != access.AuthPAT && h.isAdminAccount(r.Context(), p.AccountID),
		Chapters:       chapters,
		Segments:       seg,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		chs := toChapterDTOs(updated.Chapters)
		if chs == nil {
			chs = []ChapterDTO{}
		}
		h.Responder.OK(w, r, PartChaptersData{
			VideoUUID: ref,
			PartID:    updated.PartID,
			Duration:  updated.Duration,
			Chapters:  chs,
			Segments:  toPartSegmentsDTO(updated.Segments),
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrPartNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.part_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

// HeatmapHandlers serves the audience replay/seek heatmap routes owned by domains.videos.heatmap.
type HeatmapHandlers struct {
	Store        api.Store
	Buffer       api.HeatmapService
	Following    Following
	Entitlements entitlement.Evaluator
	Guard        Guard
	Responder    transport.Responder
	Admission    admission.Policy
	Clock        clock.Source
}

func (h HeatmapHandlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/parts/{partId}/heatmap-events", Handle: h.Guard.Optional(h.recordHeatmapEvents)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/parts/{partId}/heatmap", PATScope: "videos:read", Handle: h.Guard.Optional(h.getHeatmap)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "videos"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h HeatmapHandlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func hasPart(v api.Video, partID int) bool {
	for _, p := range v.Parts {
		if p.PartID == partID {
			return true
		}
	}
	return false
}

func (h HeatmapHandlers) recordHeatmapEvents(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("partId")))
	if ref == "" || err != nil || partID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var subject admission.Subject
	if viewer != nil {
		subject = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, subject)
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	var in RecordHeatmapEventsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Events) == 0 || len(in.Events) > heatmap.MaxEventsPerCall {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	events := make([]heatmap.Event, 0, len(in.Events))
	for _, ev := range in.Events {
		kind := strings.TrimSpace(ev.Kind)
		if ev.Bucket < 0 || ev.Bucket >= heatmap.BucketCount || (kind != "replay" && kind != "seek") {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		events = append(events, heatmap.Event{Bucket: ev.Bucket, Kind: kind})
	}
	v, err := h.Store.GetByRef(r.Context(), ref, false)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	if !checkViewerVideoAccess(w, r, v, viewer, h.Store, h.Following, h.Entitlements, h.Guard, h.Responder, h.Clock) {
		return
	}
	if !hasPart(v, partID) {
		h.writeErr(w, r, http.StatusNotFound, "videos.part_not_found")
		return
	}
	if h.Buffer != nil {
		h.Buffer.Record(v.VideoUUID, partID, events)
	}
	h.Responder.NoContent(w, r)
}

func (h HeatmapHandlers) getHeatmap(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("partId")))
	if ref == "" || err != nil || partID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	v, err := h.Store.GetByRef(r.Context(), ref, false)
	if errors.Is(err, api.ErrNotFound) && viewer != nil {
		draft, dErr := h.Store.GetByRef(r.Context(), ref, true)
		if dErr == nil && isOwnerOrCoCreator(draft, viewer) {
			v, err = draft, nil
		}
	}
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	if !checkViewerVideoAccess(w, r, v, viewer, h.Store, h.Following, h.Entitlements, h.Guard, h.Responder, h.Clock) {
		return
	}
	if !hasPart(v, partID) {
		h.writeErr(w, r, http.StatusNotFound, "videos.part_not_found")
		return
	}
	snap, err := h.Buffer.Get(r.Context(), v.VideoUUID, partID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	h.Responder.OK(w, r, HeatmapData{
		VideoUUID:    snap.VideoUUID,
		PartID:       snap.PartID,
		Curve:        snap.Curve,
		PeakBuckets:  snap.PeakBuckets,
		TotalSamples: snap.TotalSamples,
		UpdatedAt:    formatMillis(snap.UpdatedAt),
	})
}
