package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type PatternClassifier interface {
	Classify(string) (valid, safe bool)
}

type Handlers struct {
	Store     api.Store
	Patterns  PatternClassifier
	Guard     Guard
	Responder transport.Responder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me/blocks", Handle: h.Guard.RequireSession(h.list)},
		{Method: http.MethodPost, Path: "/api/v1/me/blocks", Handle: h.Guard.RequireSession(h.create)},
		{Method: http.MethodDelete, Path: "/api/v1/me/blocks/{ruleId}", Handle: h.Guard.RequireSession(h.delete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "blocking"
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

func validKind(k string) bool {
	switch k {
	case api.KindUser, api.KindHideUser, api.KindTag, api.KindKeyword, api.KindRegex:
		return true
	default:
		return false
	}
}

func (h Handlers) list(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_pagination", errs...)
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind != "" && !validKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_kind")
		return
	}
	rows, total, err := h.Store.List(r.Context(), api.ListQuery{
		ActorAccountID: p.AccountID,
		Kind:           kind,
		Page:           pg.Page,
		PageSize:       pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "blocking.service_unavailable")
		return
	}
	out := make([]BlockRuleData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toRuleData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) create(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateBlockRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind := strings.TrimSpace(in.Kind)
	if !validKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_kind")
		return
	}
	req := api.CreateRuleInput{
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		Kind:           kind,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	switch kind {
	case api.KindUser, api.KindHideUser:
		if in.TargetUID <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_input")
			return
		}
		if in.TargetUID == p.UID {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.cannot_block_self")
			return
		}
		req.TargetUID = in.TargetUID
	case api.KindTag:
		if in.TagID <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_input")
			return
		}
		req.TagID = in.TagID
	case api.KindKeyword:
		kw := strings.TrimSpace(in.Value)
		if kw == "" || utf8.RuneCountInString(kw) > 30 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_input")
			return
		}
		req.Value = kw
	case api.KindRegex:
		expr := strings.TrimSpace(in.Value)
		if expr == "" || utf8.RuneCountInString(expr) > 64 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_input")
			return
		}
		if h.Patterns != nil {
			valid, safe := h.Patterns.Classify(expr)
			if !valid {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_regex")
				return
			}
			if !safe {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.unsafe_regex")
				return
			}
		}
		req.Value = expr
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "blocking.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Create(r.Context(), req)
	switch {
	case err == nil:
		h.Responder.Created(w, r, toRuleData(saved))
	case errors.Is(err, api.ErrCannotBlockSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.cannot_block_self")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "blocking.target_not_found")
	case errors.Is(err, api.ErrAlreadyExists):
		h.writeErr(w, r, http.StatusConflict, "blocking.already_exists")
	case errors.Is(err, api.ErrQuotaExceeded):
		h.writeErr(w, r, http.StatusConflict, "blocking.quota_exceeded")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "blocking.service_unavailable")
	}
}

func (h Handlers) delete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ruleID := strings.TrimSpace(r.PathValue("ruleId"))
	if ruleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "blocking.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "blocking.rate_limited", nil)
		return
	}
	defer release()
	err := h.Store.Delete(r.Context(), p.AccountID, ruleID)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "blocking.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "blocking.service_unavailable")
	}
}
