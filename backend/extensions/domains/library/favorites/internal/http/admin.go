package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

const permModerateFavorites = "admin.moderation.cases.review"

type adminFavoritesStore interface {
	ListAdminFolders(ctx context.Context, visibility, query string, ownerUID *int64, page, pageSize int) ([]api.Folder, int64, error)
	AdminUpdateFolder(ctx context.Context, favoriteID int64, visibility, title, cover *string, now int64) (api.Folder, error)
}

type AdminUpdateFolderRequest struct {
	Visibility *string `json:"visibility,omitempty"`
	Title      *string `json:"title,omitempty"`
	ClearCover bool    `json:"clearCover,omitempty"`
}

func (h Handlers) adminListFolders(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminFavoritesStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_pagination", errs...)
		return
	}
	q := r.URL.Query()
	vis := strings.ToLower(strings.TrimSpace(q.Get("visibility")))
	if vis != "" && vis != "all" && !validVisibility(vis) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_visibility")
		return
	}
	var ownerUID *int64
	if rawUID := strings.TrimSpace(q.Get("ownerUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_uid")
			return
		}
		ownerUID = &uid
	}
	rows, total, err := as.ListAdminFolders(r.Context(), vis, strings.TrimSpace(q.Get("q")), ownerUID, pg.Page, pg.PageSize)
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

func (h Handlers) adminUpdateFolder(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminFavoritesStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
		return
	}
	favID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("favoriteId")), 10, 64)
	if err != nil || favID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_id")
		return
	}
	var in AdminUpdateFolderRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	var visPtr, titlePtr, coverPtr *string
	if in.Visibility != nil {
		v := strings.ToLower(strings.TrimSpace(*in.Visibility))
		if !validVisibility(v) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_visibility")
			return
		}
		visPtr = &v
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > 80 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
			return
		}
		titlePtr = &t
	}
	if in.ClearCover {
		empty := ""
		coverPtr = &empty
	}
	if visPtr == nil && titlePtr == nil && coverPtr == nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "favorites.invalid_input")
		return
	}
	updated, err := as.AdminUpdateFolder(r.Context(), favID, visPtr, titlePtr, coverPtr, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toFolderData(updated))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "favorites.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "favorites.service_unavailable")
	}
}
