package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/locales"
)

const (
	favoriteCoverMaxBytes = 10 << 20 // 10 MiB
	maxReorderItems       = 200
	maxBatchTransferItems = 100
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type ListGuard interface {
	RunBounded(http.ResponseWriter, *http.Request, transport.Responder, func())
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.0.0.
type DirectUploadGrant = domain.DirectUploadGrant

// PurposeUploadSigner structurally matches assets.purpose-upload@1.0.0.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

type Handlers struct {
	Store         api.Repository
	Guard         Guard
	Responder     transport.Responder
	Lists         ListGuard
	PurposeUpload PurposeUploadSigner
	Admission     admission.Policy
	Clock         clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me/favorites", Handle: h.Guard.RequireSession(h.list)},
		{Method: http.MethodPost, Path: "/api/v1/me/favorites", Handle: h.Guard.RequireActiveSession(h.create)},
		{Method: http.MethodPatch, Path: "/api/v1/me/favorites/{favoriteId}", Handle: h.Guard.RequireActiveSession(h.update)},
		{Method: http.MethodDelete, Path: "/api/v1/me/favorites/{favoriteId}", Handle: h.Guard.RequireSession(h.delete)},
		{Method: http.MethodPut, Path: "/api/v1/me/favorites/{favoriteId}/videos/{videoRef}", Handle: h.Guard.RequireActiveSession(h.addVideo)},
		{Method: http.MethodDelete, Path: "/api/v1/me/favorites/{favoriteId}/videos/{videoRef}", Handle: h.Guard.RequireSession(h.removeVideo)},
		{Method: http.MethodGet, Path: "/api/v1/me/favorites/{favoriteId}/videos", Handle: h.Guard.RequireSession(h.listVideos)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/favorites", Handle: h.Guard.Optional(h.listUserFavorites)},

		// Polymorphic items, sorting, search, and cross-folder batch transfer
		{Method: http.MethodPost, Path: "/api/v1/favorites/cover-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createCoverSession)},
		{Method: http.MethodPut, Path: "/api/v1/me/favorites/{favoriteId}/items/{targetType}/{targetRef}", Handle: h.Guard.RequireActiveSession(h.addItem)},
		{Method: http.MethodDelete, Path: "/api/v1/me/favorites/{favoriteId}/items/{targetType}/{targetRef}", Handle: h.Guard.RequireSession(h.removeItem)},
		{Method: http.MethodGet, Path: "/api/v1/me/favorites/{favoriteId}/items", Handle: h.Guard.RequireSession(h.listItems)},
		{Method: http.MethodPatch, Path: "/api/v1/me/favorites/{favoriteId}/items/reorder", Handle: h.Guard.RequireActiveSession(h.reorderItems)},
		{Method: http.MethodPost, Path: "/api/v1/me/favorites/items/batch-transfer", Handle: h.Guard.RequireActiveSession(h.batchTransfer)},

		// Public playlists, subscriptions, collaborative folders, and activity logs
		{Method: http.MethodGet, Path: "/api/v1/favorites/{favoriteId}", Handle: h.Guard.Optional(h.getFolderDetail)},
		{Method: http.MethodPut, Path: "/api/v1/favorites/{favoriteId}/subscribe", Handle: h.Guard.RequireActiveSession(h.subscribe)},
		{Method: http.MethodDelete, Path: "/api/v1/favorites/{favoriteId}/subscribe", Handle: h.Guard.RequireSession(h.unsubscribe)},
		{Method: http.MethodGet, Path: "/api/v1/me/favorite-subscriptions", Handle: h.Guard.RequireSession(h.listSubscriptions)},
		{Method: http.MethodGet, Path: "/api/v1/me/favorites/{favoriteId}/collaborators", Handle: h.Guard.RequireSession(h.listCollaborators)},
		{Method: http.MethodPut, Path: "/api/v1/me/favorites/{favoriteId}/collaborators/{uid}", Handle: h.Guard.RequireActiveSession(h.upsertCollaborator)},
		{Method: http.MethodDelete, Path: "/api/v1/me/favorites/{favoriteId}/collaborators/{uid}", Handle: h.Guard.RequireSession(h.removeCollaborator)},
		{Method: http.MethodGet, Path: "/api/v1/favorites/{favoriteId}/activity-logs", Handle: h.Guard.Optional(h.listActivityLogs)},
		{Method: http.MethodGet, Path: "/api/v1/admin/favorites", Permission: permModerateFavorites, Handle: h.Guard.RequirePermission(permModerateFavorites, h.adminListFolders)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/favorites/{favoriteId}", Permission: permModerateFavorites, Handle: h.Guard.RequirePermission(permModerateFavorites, h.adminUpdateFolder)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "favorites"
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

func validVisibility(v string) bool {
	return v == api.VisibilityPublic || v == api.VisibilityPrivate
}

func validSafeRef(ref string) bool {
	return ref != "" && utf8.RuneCountInString(ref) <= 128 && !strings.ContainsAny(ref, "/\\?#\x00\r\n")
}

func validCoverContentType(ct string) bool {
	switch ct {
	case "", "image/*", "image/jpeg", "image/png", "image/webp", "image/avif", "image/gif":
		return true
	default:
		return false
	}
}

func (h Handlers) list(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt", "updatedAt", "favoriteId"}, "createdAt", "desc")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_pagination", errs...)
			return
		}
		rows, total, err := h.Store.ListByOwner(r.Context(), api.ListQuery{
			OwnerAccountID: p.AccountID,
			Page:           pg.Page,
			PageSize:       pg.PageSize,
			SortBy:         pg.SortBy,
			SortOrder:      pg.SortOrder,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
			return
		}
		out := make([]FolderData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toFolderData(row))
		}
		h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
			Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
		}})
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}

func (h Handlers) listUserFavorites(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	run := func() {
		uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_uid")
			return
		}
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt", "updatedAt", "favoriteId"}, "createdAt", "desc")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_pagination", errs...)
			return
		}
		var viewerID string
		if viewer != nil {
			viewerID = viewer.AccountID
		}
		rows, total, err := h.Store.ListPublicByUID(r.Context(), api.PublicListQuery{
			TargetUID:       uid,
			ViewerAccountID: viewerID,
			Page:            pg.Page,
			PageSize:        pg.PageSize,
			SortBy:          pg.SortBy,
			SortOrder:       pg.SortOrder,
		})
		switch {
		case err == nil:
			out := make([]FolderData, 0, len(rows))
			for _, row := range rows {
				out = append(out, toFolderData(row))
			}
			h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
				Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
			}})
		case errors.Is(err, api.ErrTargetNotFound):
			h.writeErr(w, r, http.StatusNotFound, "favorites.target_not_found")
		case errors.Is(err, api.ErrPrivacyRestricted):
			h.writeErr(w, r, http.StatusForbidden, "favorites.privacy_restricted")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		}
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}

func (h Handlers) createCoverSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.upload_unavailable")
		return
	}
	contentType := "image/*"
	if r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 {
		var in CoverUploadSessionRequest
		if !h.Responder.Decode(w, r, &in) {
			return
		}
		ct := strings.TrimSpace(in.ContentType)
		if !validCoverContentType(ct) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
			return
		}
		if ct != "" {
			contentType = ct
		}
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "favorites.origin_denied")
		return
	}
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, api.PurposeFavoriteCover, contentType, favoriteCoverMaxBytes)
	if err != nil || grant.UploadURL == "" || grant.AssetKey == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, CoverUploadGrantData{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
	})
}

func (h Handlers) create(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateFolderRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	cover := strings.TrimSpace(in.Cover)
	vis := strings.TrimSpace(in.Visibility)
	if vis == "" {
		vis = api.VisibilityPublic
	}
	if title == "" || utf8.RuneCountInString(title) > 80 || utf8.RuneCountInString(desc) > 500 || utf8.RuneCountInString(cover) > 256 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
		return
	}
	if !validVisibility(vis) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_visibility")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Create(r.Context(), api.CreateFolderInput{
		OwnerAccountID: p.AccountID,
		OwnerUID:       p.UID,
		Title:          title,
		Description:    desc,
		Cover:          cover,
		Visibility:     vis,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.Created(w, r, toFolderData(saved))
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "favorites.asset_ownership_mismatch")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) update(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	var in UpdateFolderRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch := api.UpdateFolderInput{
		FavoriteID:     favID,
		OwnerAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	if in.Title.Set {
		if in.Title.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
			return
		}
		t := strings.TrimSpace(in.Title.Value)
		if t == "" || utf8.RuneCountInString(t) > 80 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
			return
		}
		patch.Title = &t
	}
	if in.Description.Set {
		v := ""
		if !in.Description.Null {
			v = strings.TrimSpace(in.Description.Value)
			if utf8.RuneCountInString(v) > 500 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
				return
			}
		}
		patch.Description = &v
	}
	if in.Cover.Set {
		v := ""
		if !in.Cover.Null {
			v = strings.TrimSpace(in.Cover.Value)
			if utf8.RuneCountInString(v) > 256 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
				return
			}
		}
		patch.Cover = &v
	}
	if in.Visibility.Set {
		if in.Visibility.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_visibility")
			return
		}
		v := strings.TrimSpace(in.Visibility.Value)
		if !validVisibility(v) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_visibility")
			return
		}
		patch.Visibility = &v
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Update(r.Context(), patch)
	switch {
	case err == nil:
		h.Responder.OK(w, r, toFolderData(saved))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "favorites.asset_ownership_mismatch")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) delete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()
	err = h.Store.Delete(r.Context(), p.AccountID, favID)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) addVideo(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	videoRef := strings.TrimSpace(r.PathValue("videoRef"))
	if videoRef == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()
	item, err := h.Store.AddVideo(r.Context(), p.AccountID, favID, videoRef, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toFavoriteVideoData(item))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.video_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	case errors.Is(err, api.ErrFolderFull):
		h.writeErr(w, r, http.StatusConflict, "favorites.folder_full")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) removeVideo(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	videoRef := strings.TrimSpace(r.PathValue("videoRef"))
	if videoRef == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()
	err = h.Store.RemoveVideo(r.Context(), p.AccountID, favID, videoRef, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) listVideos(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
		if err != nil || favID <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
			return
		}
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_pagination", errs...)
			return
		}
		rows, total, err := h.Store.ListVideos(r.Context(), p.AccountID, favID, pg.Page, pg.PageSize)
		switch {
		case err == nil:
			out := make([]FavoriteVideoData, 0, len(rows))
			for _, row := range rows {
				out = append(out, toFavoriteVideoData(row))
			}
			h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
				Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
			}})
		case errors.Is(err, api.ErrNotFound):
			h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
		case errors.Is(err, api.ErrForbidden):
			h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
		case errors.Is(err, api.ErrPrivacyRestricted):
			h.writeErr(w, r, http.StatusForbidden, "favorites.privacy_restricted")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		}
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}

func (h Handlers) addItem(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetRef := strings.TrimSpace(r.PathValue("targetRef"))
	if !api.ValidTargetType(targetType) || !validSafeRef(targetRef) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_target")
		return
	}
	input := api.UpsertItemInput{
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		FavoriteID:     favID,
		TargetType:     targetType,
		TargetRef:      targetRef,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	if r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 {
		var in UpsertItemRequest
		if !h.Responder.Decode(w, r, &in) {
			return
		}
		if in.Title.Set {
			v := ""
			if !in.Title.Null {
				v = strings.TrimSpace(in.Title.Value)
				if utf8.RuneCountInString(v) > 200 {
					h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
					return
				}
			}
			input.Title = &v
		}
		if in.Note.Set {
			v := ""
			if !in.Note.Null {
				v = strings.TrimSpace(in.Note.Value)
				if utf8.RuneCountInString(v) > 500 {
					h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
					return
				}
			}
			input.Note = &v
		}
		if in.SortWeight.Set {
			if in.SortWeight.Null {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
				return
			}
			wVal := in.SortWeight.Value
			input.SortWeight = &wVal
		}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	saved, err := h.Store.AddItem(r.Context(), input)
	switch {
	case err == nil:
		h.Responder.OK(w, r, toFavoriteItemData(saved))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.video_not_found")
	case errors.Is(err, api.ErrItemNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.item_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	case errors.Is(err, api.ErrFolderFull):
		h.writeErr(w, r, http.StatusConflict, "favorites.folder_full")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) removeItem(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetRef := strings.TrimSpace(r.PathValue("targetRef"))
	if !api.ValidTargetType(targetType) || !validSafeRef(targetRef) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_target")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	err = h.Store.RemoveItem(r.Context(), p.AccountID, p.UID, favID, targetType, targetRef, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrItemNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.item_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) listItems(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
		if err != nil || favID <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
			return
		}
		qParams := r.URL.Query()
		pg, errs := transport.ParseOffsetPage(qParams, 20, 100, []string{api.SortCustom, api.SortAddedDesc, api.SortAddedAsc}, api.SortAddedDesc, "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_pagination", errs...)
			return
		}
		targetType := strings.TrimSpace(qParams.Get("targetType"))
		if targetType != "" && !api.ValidTargetType(targetType) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_target")
			return
		}
		search := strings.TrimSpace(qParams.Get("q"))
		if utf8.RuneCountInString(search) > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
			return
		}
		rows, total, err := h.Store.ListItems(r.Context(), api.ListItemsQuery{
			ViewerAccountID: p.AccountID,
			FavoriteID:      favID,
			TargetType:      targetType,
			Query:           search,
			Sort:            pg.SortBy,
			Page:            pg.Page,
			PageSize:        pg.PageSize,
		})
		switch {
		case err == nil:
			out := make([]FavoriteItemData, 0, len(rows))
			for _, row := range rows {
				out = append(out, toFavoriteItemData(row))
			}
			h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
				Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
			}})
		case errors.Is(err, api.ErrNotFound):
			h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
		case errors.Is(err, api.ErrForbidden):
			h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
		case errors.Is(err, api.ErrPrivacyRestricted):
			h.writeErr(w, r, http.StatusForbidden, "favorites.privacy_restricted")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		}
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}

func (h Handlers) reorderItems(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	var in ReorderItemsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Items) == 0 || len(in.Items) > maxReorderItems {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
		return
	}
	items := make([]api.ReorderItemInput, 0, len(in.Items))
	for idx, it := range in.Items {
		tt := strings.TrimSpace(it.TargetType)
		tr := strings.TrimSpace(it.TargetRef)
		if !api.ValidTargetType(tt) || !validSafeRef(tr) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_target")
			return
		}
		weight := int64(idx + 1)
		if it.SortWeight != nil {
			weight = *it.SortWeight
		}
		items = append(items, api.ReorderItemInput{
			TargetType: tt,
			TargetRef:  tr,
			SortWeight: weight,
		})
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	updated, err := h.Store.ReorderItems(r.Context(), p.AccountID, p.UID, favID, items, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, ReorderItemsData{FavoriteID: favID, UpdatedCount: updated})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) batchTransfer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in BatchTransferRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	mode := strings.TrimSpace(in.Mode)
	if (mode != api.TransferModeMove && mode != api.TransferModeCopy) ||
		in.SourceFavoriteID <= 0 || in.TargetFavoriteID <= 0 ||
		in.SourceFavoriteID == in.TargetFavoriteID ||
		len(in.Items) == 0 || len(in.Items) > maxBatchTransferItems {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_transfer")
		return
	}
	refs := make([]api.TransferItemRef, 0, len(in.Items))
	for _, it := range in.Items {
		tt := strings.TrimSpace(it.TargetType)
		tr := strings.TrimSpace(it.TargetRef)
		if !api.ValidTargetType(tt) || !validSafeRef(tr) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_target")
			return
		}
		refs = append(refs, api.TransferItemRef{TargetType: tt, TargetRef: tr})
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	res, err := h.Store.BatchTransfer(r.Context(), api.BatchTransferInput{
		ActorAccountID:   p.AccountID,
		ActorUID:         p.UID,
		Mode:             mode,
		SourceFavoriteID: in.SourceFavoriteID,
		TargetFavoriteID: in.TargetFavoriteID,
		Items:            refs,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.OK(w, r, BatchTransferData{
			Mode:             res.Mode,
			SourceFavoriteID: res.SourceFavoriteID,
			TargetFavoriteID: res.TargetFavoriteID,
			TransferredCount: res.TransferredCount,
			SkippedCount:     res.SkippedCount,
		})
	case errors.Is(err, api.ErrInvalidTransfer):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_transfer")
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	case errors.Is(err, api.ErrFolderFull):
		h.writeErr(w, r, http.StatusConflict, "favorites.folder_full")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) getFolderDetail(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	detail, err := h.Store.GetFolderDetail(r.Context(), viewerID, favID)
	switch {
	case err == nil:
		if detail.Folder.Visibility == api.VisibilityPrivate || detail.ViewerRole != "" {
			w.Header().Set("Cache-Control", "no-store")
		}
		h.Responder.OK(w, r, toFolderDetailData(detail))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	case errors.Is(err, api.ErrPrivacyRestricted):
		h.writeErr(w, r, http.StatusForbidden, "favorites.privacy_restricted")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) subscribe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	folder, _, err := h.Store.Subscribe(r.Context(), p.AccountID, p.UID, favID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, SubscriptionStatusData{
			FavoriteID:      folder.FavoriteID,
			Subscribed:      true,
			SubscriberCount: folder.SubscriberCount,
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	case errors.Is(err, api.ErrPrivacyRestricted):
		h.writeErr(w, r, http.StatusForbidden, "favorites.privacy_restricted")
	case errors.Is(err, api.ErrSelfOperation):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.self_operation")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) unsubscribe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	if err := h.Store.Unsubscribe(r.Context(), p.AccountID, favID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) listSubscriptions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_pagination", errs...)
			return
		}
		rows, total, err := h.Store.ListSubscriptions(r.Context(), p.AccountID, pg.Page, pg.PageSize)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
			return
		}
		out := make([]FolderSubscriptionData, 0, len(rows))
		for _, row := range rows {
			out = append(out, FolderSubscriptionData{
				Folder:       toFolderData(row.Folder),
				SubscribedAt: formatMillis(row.SubscribedAt),
			})
		}
		h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
			Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
		}})
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}

func (h Handlers) listCollaborators(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	rows, err := h.Store.ListCollaborators(r.Context(), p.AccountID, favID)
	switch {
	case err == nil:
		out := make([]CollaboratorData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toCollaboratorData(row))
		}
		h.Responder.OK(w, r, out)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) upsertCollaborator(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	targetUID, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || targetUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_uid")
		return
	}
	role := api.RoleEditor
	if r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 {
		var in UpsertCollaboratorRequest
		if !h.Responder.Decode(w, r, &in) {
			return
		}
		if trimmed := strings.TrimSpace(in.Role); trimmed != "" {
			role = trimmed
		}
	}
	if !api.ValidCollaboratorRole(role) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_role")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	saved, err := h.Store.UpsertCollaborator(r.Context(), p.AccountID, p.UID, favID, targetUID, role, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toCollaboratorData(saved))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.target_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	case errors.Is(err, api.ErrPrivacyRestricted):
		h.writeErr(w, r, http.StatusForbidden, "favorites.privacy_restricted")
	case errors.Is(err, api.ErrSelfOperation):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.self_operation")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) removeCollaborator(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	targetUID, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if err != nil || targetUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_uid")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "favorites.rate_limited", nil)
		return
	}
	defer release()

	err = h.Store.RemoveCollaborator(r.Context(), p.AccountID, p.UID, favID, targetUID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}

func (h Handlers) listActivityLogs(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		favID, err := strconv.ParseInt(r.PathValue("favoriteId"), 10, 64)
		if err != nil || favID <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
			return
		}
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_pagination", errs...)
			return
		}
		var viewerID string
		if viewer != nil {
			viewerID = viewer.AccountID
		}
		rows, total, err := h.Store.ListActivityLogs(r.Context(), viewerID, favID, pg.Page, pg.PageSize)
		switch {
		case err == nil:
			out := make([]ActivityLogData, 0, len(rows))
			for _, row := range rows {
				out = append(out, toActivityLogData(row))
			}
			h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
				Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
			}})
		case errors.Is(err, api.ErrNotFound):
			h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
		case errors.Is(err, api.ErrForbidden):
			h.writeErr(w, r, http.StatusForbidden, "favorites.forbidden")
		case errors.Is(err, api.ErrPrivacyRestricted):
			h.writeErr(w, r, http.StatusForbidden, "favorites.privacy_restricted")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		}
	}
	if h.Lists != nil {
		h.Lists.RunBounded(w, r, h.Responder, run)
		return
	}
	run()
}
