package httpapi

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type ListGuard interface {
	RunBounded(http.ResponseWriter, *http.Request, transport.Responder, func())
}

type Handlers struct {
	Writer    api.Writer
	Reader    api.Reader
	Guard     Guard
	Responder transport.Responder
	Lists     ListGuard
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPut, Path: "/api/v1/me/history/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.upsert)},
		{Method: http.MethodDelete, Path: "/api/v1/me/history/{targetType}/{targetId}", Handle: h.Guard.RequireSession(h.deleteEntry)},
		{Method: http.MethodDelete, Path: "/api/v1/me/history", Handle: h.Guard.RequireSession(h.clearAll)},
		{Method: http.MethodGet, Path: "/api/v1/me/history", Handle: h.Guard.RequireSession(h.list)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "history"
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

func validTargetType(t string) bool {
	return t == api.TargetVideo || t == api.TargetPhoto
}

func (h Handlers) upsert(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !validTargetType(targetType) || targetID == "" || utf8.RuneCountInString(targetID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	var in UpsertHistoryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	req := api.UpsertInput{
		AccountID:  p.AccountID,
		UID:        p.UID,
		TargetType: targetType,
		TargetID:   targetID,
		Now:        clock.Now(h.Clock).UnixMilli(),
	}
	if in.Anchor.Set {
		v := ""
		if !in.Anchor.Null {
			v = strings.TrimSpace(in.Anchor.Value)
			if utf8.RuneCountInString(v) > 128 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
				return
			}
		}
		req.Anchor = &v
	}
	if in.Title.Set {
		v := ""
		if !in.Title.Null {
			v = strings.TrimSpace(in.Title.Value)
			if utf8.RuneCountInString(v) > 200 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
				return
			}
		}
		req.Title = &v
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Writer.Upsert(r.Context(), req)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toEntryData(saved))
}

func (h Handlers) deleteEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.TrimSpace(r.PathValue("targetType"))
	targetID := strings.TrimSpace(r.PathValue("targetId"))
	if !validTargetType(targetType) || targetID == "" || utf8.RuneCountInString(targetID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if err := h.Writer.DeleteEntry(r.Context(), p.AccountID, targetType, targetID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) clearAll(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "history.rate_limited", nil)
		return
	}
	defer release()
	if err := h.Writer.ClearAll(r.Context(), p.AccountID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) list(w http.ResponseWriter, r *http.Request, p access.Principal) {
	run := func() {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_pagination", errs...)
			return
		}
		targetType := strings.TrimSpace(r.URL.Query().Get("targetType"))
		if targetType != "" && !validTargetType(targetType) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_target")
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("query"))
		if utf8.RuneCountInString(query) > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "history.invalid_input")
			return
		}
		rows, total, err := h.Reader.List(r.Context(), api.ListQuery{
			AccountID:  p.AccountID,
			TargetType: targetType,
			Query:      query,
			Page:       pg.Page,
			PageSize:   pg.PageSize,
		})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "history.service_unavailable")
			return
		}
		out := make([]HistoryEntryData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toEntryData(row))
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
