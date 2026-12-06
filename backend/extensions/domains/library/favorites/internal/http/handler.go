package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/locales"
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type ListGuard interface {
	RunBounded(http.ResponseWriter, *http.Request, transport.Responder, func())
}

type Handlers struct {
	Store     api.Repository
	Guard     Guard
	Responder transport.Responder
	Lists     ListGuard
	Admission admission.Policy
	Clock     clock.Source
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
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toFolderData(saved))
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
