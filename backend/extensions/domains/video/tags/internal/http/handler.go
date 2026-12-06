package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Handlers struct {
	Store     api.Repository
	Guard     Guard
	Responder transport.Responder
	Admission admission.Policy
	Audit     audit.Recorder
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/tags", Handle: http.HandlerFunc(h.search)},
		{Method: http.MethodPost, Path: "/api/v1/tags", Handle: h.Guard.RequireActiveSession(h.create)},
		{Method: http.MethodGet, Path: "/api/v1/tags/{tagId}", Handle: http.HandlerFunc(h.getByID)},
		{Method: http.MethodPatch, Path: "/api/v1/tags/{tagId}", Handle: h.Guard.RequireActiveSession(h.update)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/tags/{tagId}", Permission: "admin.tags.moderate", Handle: h.Guard.RequirePermission("admin.tags.moderate", h.adminDelete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "tags"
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

func validateLocalizedNames(raw []LocalizedNameDTO) ([]api.LocalizedName, string) {
	if len(raw) == 0 || len(raw) > 32 {
		return nil, "tags.invalid_input"
	}
	names := make([]api.LocalizedName, 0, len(raw))
	seenLocale := map[string]bool{}
	for _, n := range raw {
		loc := strings.TrimSpace(n.Locale)
		if !expression.IsCanonicalBCP47(loc) {
			return nil, "tags.invalid_locale"
		}
		if seenLocale[strings.ToLower(loc)] {
			return nil, "tags.invalid_input"
		}
		seenLocale[strings.ToLower(loc)] = true
		primary := strings.TrimSpace(n.PrimaryName)
		if primary == "" || utf8.RuneCountInString(primary) > 40 {
			return nil, "tags.invalid_input"
		}
		var aliases []string
		for _, a := range n.Aliases {
			a = strings.TrimSpace(a)
			if a == "" {
				continue
			}
			if utf8.RuneCountInString(a) > 40 {
				return nil, "tags.invalid_input"
			}
			aliases = append(aliases, a)
		}
		names = append(names, api.LocalizedName{Locale: loc, PrimaryName: primary, Aliases: aliases})
	}
	return names, ""
}

func (h Handlers) search(w http.ResponseWriter, r *http.Request) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_pagination", errs...)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if utf8.RuneCountInString(query) > 64 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	var ids []int64
	if rawIDs := strings.TrimSpace(r.URL.Query().Get("ids")); rawIDs != "" {
		for _, part := range strings.Split(rawIDs, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := strconv.ParseInt(part, 10, 64)
			if err != nil || id <= 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
				return
			}
			ids = append(ids, id)
			if len(ids) > 100 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
				return
			}
		}
	}
	rows, total, err := h.Store.Search(r.Context(), api.SearchQuery{
		Query:           query,
		IDs:             ids,
		AcceptedLocales: transport.AcceptedLocales(r.Context()),
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	out := make([]TagData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toTagData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("tagId"), 10, 64)
	if err != nil || id <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	row, err := h.Store.GetByID(r.Context(), id, transport.AcceptedLocales(r.Context()))
	switch {
	case err == nil:
		h.Responder.OK(w, r, toTagData(row))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) create(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateTagRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Names) == 0 || len(in.Names) > 32 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	defLocale := strings.TrimSpace(in.DefaultLocale)
	if defLocale == "" {
		defLocale = strings.TrimSpace(in.Names[0].Locale)
	}
	if !expression.IsCanonicalBCP47(defLocale) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_locale")
		return
	}
	names, errCode := validateLocalizedNames(in.Names)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "tags.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		DefaultLocale: defLocale,
		Names:         names,
		Now:           clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.Created(w, r, toTagData(saved))
	case errors.Is(err, api.ErrDuplicate):
		h.writeErr(w, r, http.StatusConflict, "tags.duplicate_name")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) update(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("tagId"), 10, 64)
	if err != nil || id <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	var in UpdateTagRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	var defPtr *string
	if def := strings.TrimSpace(in.DefaultLocale); def != "" {
		if !expression.IsCanonicalBCP47(def) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_locale")
			return
		}
		defPtr = &def
	}
	var names []api.LocalizedName
	if len(in.Names) > 0 {
		var errCode string
		names, errCode = validateLocalizedNames(in.Names)
		if errCode != "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
			return
		}
	}
	if defPtr == nil && len(names) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "tags.rate_limited", nil)
		return
	}
	defer release()
	updated, err := h.Store.Update(r.Context(), api.UpdateInput{
		TagID:         id,
		DefaultLocale: defPtr,
		Names:         names,
		Now:           clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.OK(w, r, toTagData(updated))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	case errors.Is(err, api.ErrDuplicate):
		h.writeErr(w, r, http.StatusConflict, "tags.duplicate_name")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("tagId"), 10, 64)
	if err != nil || id <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	err = h.Store.Delete(r.Context(), id)
	event := audit.Event{Action: audit.Define("tags.admin.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("video_tag", strconv.FormatInt(id, 10)), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}
