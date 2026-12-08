package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/diff"
)

func (h Handlers) listRevisions(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	entry, err := h.Store.GetEntryByRef(r.Context(), entryRef)
	if errors.Is(err, api.ErrNotFound) || (err == nil && entry.Status != api.StatusPublished) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_pagination", errs...)
		return
	}

	revs, total, err := h.Store.ListRevisions(r.Context(), entry.EntryID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	editorIDs := make([]string, 0, len(revs))
	for _, rev := range revs {
		editorIDs = append(editorIDs, rev.EditorAccountID)
	}
	profiles := h.fetchProfileMap(r.Context(), editorIDs)

	items := make([]RevisionSummaryDTO, 0, len(revs))
	for _, rev := range revs {
		items = append(items, toRevisionSummary(rev, profiles))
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

func (h Handlers) diffRevisions(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	q := r.URL.Query()
	fromNum, err1 := strconv.Atoi(strings.TrimSpace(q.Get("from")))
	toNum, err2 := strconv.Atoi(strings.TrimSpace(q.Get("to")))
	if err1 != nil || err2 != nil || fromNum <= 0 || toNum <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_revision")
		return
	}

	entry, err := h.Store.GetEntryByRef(r.Context(), entryRef)
	if errors.Is(err, api.ErrNotFound) || (err == nil && entry.Status != api.StatusPublished) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	fromRev, err := h.Store.GetRevision(r.Context(), entry.EntryID, fromNum)
	if errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.revision_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	toRev, err := h.Store.GetRevision(r.Context(), entry.EntryID, toNum)
	if errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.revision_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	res := diff.Compare(revisionSnapshot(fromRev), revisionSnapshot(toRev))
	h.Responder.OK(w, r, RevisionDiffDTO{
		EntryID:      entry.EntryID,
		Slug:         entry.Slug,
		FromRevision: fromNum,
		ToRevision:   toNum,
		Diff:         toDiffResultDTO(res),
	})
}
