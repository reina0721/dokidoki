package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
)

type uidDirectory interface {
	ByUID(ctx context.Context, uid int64) (api.AccountSummary, bool, error)
}

func (h Handlers) adminListUserPasskeys(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "passkeys.invalid_input")
		return
	}
	uidDir, ok := h.Accounts.(uidDirectory)
	if !ok || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	acc, found, err := uidDir.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "passkeys.not_found")
		return
	}
	records, err := h.Store.ListCredentialsByAccount(r.Context(), acc.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	items := make([]passkeyItemDTO, 0, len(records))
	for _, rec := range records {
		items = append(items, toPasskeyItemDTO(rec))
	}
	h.Responder.OK(w, r, passkeyListResponse{Items: items})
}

func (h Handlers) adminDeleteUserPasskey(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "passkeys.invalid_input")
		return
	}
	credentialID := strings.TrimSpace(r.PathValue("credentialId"))
	if credentialID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "passkeys.invalid_input")
		return
	}
	uidDir, ok := h.Accounts.(uidDirectory)
	if !ok || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	event := audit.Event{
		Action:  auditPasskeyAdminDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("passkey", credentialID),
		Outcome: audit.Succeeded,
	}
	if h.Governance != nil {
		violation, gErr := h.Governance.CheckTargetAction(r.Context(), p.AccountID, uid, "factor_unbind")
		if gErr != nil {
			event.Outcome = audit.Failed
			_ = audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
			return
		}
		if violation != "" {
			event.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, event)
			status := http.StatusConflict
			if violation == "privilege_hierarchy_denied" {
				status = http.StatusForbidden
			}
			h.writeErr(w, r, status, "passkeys.verification_failed")
			return
		}
	}
	acc, found, err := uidDir.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "passkeys.not_found")
		return
	}
	if err := h.Store.DeleteCredential(r.Context(), acc.AccountID, credentialID); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			event.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, event)
			h.writeErr(w, r, http.StatusNotFound, "passkeys.not_found")
			return
		}
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "passkeys.unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.Responder.NoContent(w, r)
}
