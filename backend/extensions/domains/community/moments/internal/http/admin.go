package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
)

type adminMomentsStore interface {
	ListAdmin(ctx context.Context, q api.AdminListQuery) ([]api.Moment, int64, error)
}

func (h Handlers) adminList(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.StatusPending && status != api.StatusPublished && status != api.StatusRejected && status != api.StatusArchived {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && kind != api.KindShort && kind != api.KindNote {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_kind")
		return
	}
	var authorUID int64
	if rawUID := strings.TrimSpace(q.Get("authorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		authorUID = uid
	}
	kw := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(kw) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}

	adminStore, ok := h.Store.(adminMomentsStore)
	if !ok {
		rows, total, err := h.Store.ListPending(r.Context(), pg.Page, pg.PageSize)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
			return
		}
		h.Responder.OK(w, r, h.hydrateMoments(r.Context(), "", rows), &transport.Meta{
			Page: &transport.PageMeta{
				Page:     pg.Page,
				PageSize: pg.PageSize,
				Total:    total,
				HasMore:  int64(pg.Page*pg.PageSize) < total,
			},
		})
		return
	}

	rows, total, err := adminStore.ListAdmin(r.Context(), api.AdminListQuery{
		Status:    status,
		Kind:      kind,
		AuthorUID: authorUID,
		Query:     kw,
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	h.Responder.OK(w, r, h.hydrateMoments(r.Context(), "", rows), &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}
