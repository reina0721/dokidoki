package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
)

func (h Handlers) adminListUserTokens(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "pats.invalid_input")
		return
	}
	if h.Accounts == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "pats.unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "pats.unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "pats.not_found")
		return
	}
	records, err := h.Store.ListByAccount(r.Context(), acc.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "pats.unavailable")
		return
	}
	now := h.nowMillis()
	items := make([]tokenItemDTO, 0, len(records))
	for _, rec := range records {
		items = append(items, toTokenItemDTO(rec, now))
	}
	h.Responder.OK(w, r, tokenListResponse{Items: items})
}

func (h Handlers) adminRevokeUserToken(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "pats.invalid_input")
		return
	}
	tokenID := strings.TrimSpace(r.PathValue("tokenId"))
	if tokenID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "pats.invalid_input")
		return
	}
	if h.Accounts == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "pats.unavailable")
		return
	}
	event := audit.Event{
		Action:  auditAdminTokenRevoke,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("pat", tokenID),
		Outcome: audit.Succeeded,
	}
	if h.Governance != nil {
		violation, gErr := h.Governance.CheckTargetAction(r.Context(), p.AccountID, uid, "factor_unbind")
		if gErr != nil {
			event.Outcome = audit.Failed
			_ = audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusServiceUnavailable, "pats.unavailable")
			return
		}
		if violation != "" {
			event.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, event)
			status := http.StatusConflict
			if violation == "privilege_hierarchy_denied" {
				status = http.StatusForbidden
			}
			h.writeErr(w, r, status, "pats.invalid_input")
			return
		}
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "pats.unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "pats.not_found")
		return
	}
	rec, err := h.Store.RevokeToken(r.Context(), acc.AccountID, tokenID, h.nowMillis())
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			event.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusNotFound, "pats.not_found")
			return
		}
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "pats.unavailable")
		return
	}
	event.Object = audit.Ref("pat", rec.TokenID)
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.Responder.NoContent(w, r)
}
