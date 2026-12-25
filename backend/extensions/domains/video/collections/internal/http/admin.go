package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
)

const permModerateVideos = "admin.videos.moderate"

type adminCollectionStore interface {
	ListAdmin(ctx context.Context, visibility, kind, query string, ownerUID *int64, page, pageSize int) ([]api.Collection, int64, error)
	AdminDelete(ctx context.Context, collectionID string) error
}

func (h Handlers) adminListCollections(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminCollectionStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_pagination", errs...)
		return
	}
	q := r.URL.Query()
	vis := strings.ToLower(strings.TrimSpace(q.Get("visibility")))
	if vis != "" && vis != "all" && vis != api.VisibilityPublic && vis != api.VisibilityPrivate {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && kind != "all" && kind != api.KindCollection && kind != api.KindSeries {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
		return
	}
	var ownerUID *int64
	if rawUID := strings.TrimSpace(q.Get("ownerUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
			return
		}
		ownerUID = &uid
	}
	rows, total, err := as.ListAdmin(r.Context(), vis, kind, strings.TrimSpace(q.Get("q")), ownerUID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
		return
	}
	hydrated := h.hydrateCollections(r.Context(), rows, nil)
	h.Responder.OK(w, r, hydrated, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminDeleteCollection(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminCollectionStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
		return
	}
	colID := strings.TrimSpace(r.PathValue("collectionId"))
	if colID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_id")
		return
	}
	err := as.AdminDelete(r.Context(), colID)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "collections.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
	}
}
