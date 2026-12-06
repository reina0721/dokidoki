package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

type cachedDocsPage struct {
	Items []EditorialDocData
	Total int64
}

func (h Handlers) servePublicDocList(w http.ResponseWriter, r *http.Request, docType, category, query string) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"publishedAt", "updatedAt"}, "publishedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	locale := strings.TrimSpace(r.URL.Query().Get("locale"))
	cacheKey := fmt.Sprintf("list:%s:%s:%s:%s:%d:%d", docType, category, query, locale, pg.Page, pg.PageSize)

	cached, err := hotcache.GetOrLoad(r.Context(), h.editorialCache, cacheKey, func(loadCtx context.Context) (cachedDocsPage, error) {
		rows, total, loadErr := h.Store.ListEditorialDocs(loadCtx, api.ListEditorialDocsQuery{
			DocType:       docType,
			Category:      category,
			Query:         query,
			Locale:        locale,
			PublishedOnly: true,
			Page:          pg.Page,
			PageSize:      pg.PageSize,
		})
		if loadErr != nil {
			return cachedDocsPage{}, loadErr
		}
		items := make([]EditorialDocData, 0, len(rows))
		for _, row := range rows {
			items = append(items, toEditorialDocData(row, false))
		}
		return cachedDocsPage{Items: items, Total: total}, nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.serveCachedETag(w, r, int(editorialCacheTTL.Seconds()), cached.Items, pageMeta(pg.Page, pg.PageSize, cached.Total))
}

func (h Handlers) listAnnouncements(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	h.servePublicDocList(w, r, api.DocTypeAnnouncement, strings.TrimSpace(r.URL.Query().Get("category")), "")
}

func (h Handlers) getAnnouncement(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	docID := strings.TrimSpace(r.PathValue("docId"))
	if docID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.doc_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	cacheKey := "ann:" + docID
	doc, err := hotcache.GetOrLoad(r.Context(), h.editorialCache, cacheKey, func(loadCtx context.Context) (EditorialDocData, error) {
		row, loadErr := h.Store.GetEditorialDocByID(loadCtx, docID, api.DocTypeAnnouncement, true)
		if loadErr != nil {
			return EditorialDocData{}, loadErr
		}
		return toEditorialDocData(row, false), nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.serveCachedETag(w, r, int(editorialCacheTTL.Seconds()), doc, nil)
}

func (h Handlers) listChangelogs(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	h.servePublicDocList(w, r, api.DocTypeChangelog, "", "")
}

func (h Handlers) listHelpDocs(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	h.servePublicDocList(w, r, api.DocTypeHelpDoc, category, query)
}

func (h Handlers) getHelpDocBySlug(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	slug := api.NormalizeSlug(r.PathValue("slug"))
	if slug == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.doc_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	locale := strings.TrimSpace(r.URL.Query().Get("locale"))
	cacheKey := "help:" + slug + ":" + locale
	doc, err := hotcache.GetOrLoad(r.Context(), h.editorialCache, cacheKey, func(loadCtx context.Context) (EditorialDocData, error) {
		row, loadErr := h.Store.GetEditorialDocBySlug(loadCtx, api.DocTypeHelpDoc, slug, locale, true)
		if loadErr != nil {
			return EditorialDocData{}, loadErr
		}
		return toEditorialDocData(row, false), nil
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.serveCachedETag(w, r, int(editorialCacheTTL.Seconds()), doc, nil)
}

func (h Handlers) adminListDocs(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"publishedAt", "updatedAt"}, "updatedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	docType := strings.TrimSpace(r.URL.Query().Get("docType"))
	if docType != "" && !api.ValidDocType(docType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	var pubPtr *bool
	if raw := strings.TrimSpace(r.URL.Query().Get("published")); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
			return
		}
		pubPtr = &v
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListEditorialDocs(r.Context(), api.ListEditorialDocsQuery{
		DocType:   docType,
		Category:  strings.TrimSpace(r.URL.Query().Get("category")),
		Query:     strings.TrimSpace(r.URL.Query().Get("q")),
		Locale:    strings.TrimSpace(r.URL.Query().Get("locale")),
		Published: pubPtr,
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]EditorialDocData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toEditorialDocData(row, true))
	}
	h.Responder.OK(w, r, items, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) adminCreateDoc(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateEditorialDocRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	created, err := h.Store.CreateEditorialDoc(r.Context(), api.EditorialDoc{
		DocType:      in.DocType,
		Slug:         in.Slug,
		Category:     in.Category,
		VersionTag:   in.VersionTag,
		Title:        in.Title,
		Summary:      in.Summary,
		BodyMarkdown: in.BodyMarkdown,
		Pinned:       in.Pinned,
		Published:    in.Published,
		PublishedAt:  in.PublishedAt,
		Locale:       in.Locale,
		UpdatedAt:    h.nowMillis(),
		UpdatedBy:    p.AccountID,
	})
	event := audit.Event{
		Action:  audit.Define("operations.doc.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("editorial_doc", created.ID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrDocSlugTaken) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgeEditorialCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; editorial doc creation already committed.
	h.Responder.Created(w, r, toEditorialDocData(created, true))
}

func (h Handlers) adminUpdateDoc(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	docID := strings.TrimSpace(r.PathValue("docId"))
	if docID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.doc_not_found")
		return
	}
	var in UpdateEditorialDocRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	updated, err := h.Store.UpdateEditorialDoc(r.Context(), docID, api.EditorialDocPatch{
		DocType:      in.DocType,
		Slug:         in.Slug,
		Category:     in.Category,
		VersionTag:   in.VersionTag,
		Title:        in.Title,
		Summary:      in.Summary,
		BodyMarkdown: in.BodyMarkdown,
		Pinned:       in.Pinned,
		Published:    in.Published,
		PublishedAt:  in.PublishedAt,
		Locale:       in.Locale,
		UpdatedAt:    h.nowMillis(),
		UpdatedBy:    p.AccountID,
	})
	event := audit.Event{
		Action:  audit.Define("operations.doc.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("editorial_doc", docID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrDocNotFound) || errors.Is(err, api.ErrDocSlugTaken) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgeEditorialCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; editorial doc update already committed.
	h.Responder.OK(w, r, toEditorialDocData(updated, true))
}

func (h Handlers) adminDeleteDoc(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	docID := strings.TrimSpace(r.PathValue("docId"))
	if docID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.doc_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	err := h.Store.DeleteEditorialDoc(r.Context(), docID)
	event := audit.Event{
		Action:  audit.Define("operations.doc.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("editorial_doc", docID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrDocNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	h.purgeEditorialCache()
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; editorial doc deletion already committed.
	h.Responder.NoContent(w, r)
}
