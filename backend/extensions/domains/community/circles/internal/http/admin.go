package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

func (h Handlers) adminListPending(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListPendingCircles(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	items := make([]CircleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toCircleSummary(row))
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

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circleID := strings.TrimSpace(r.PathValue("circleId"))
	if circleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
		return
	}
	saved, err := h.Store.ApproveCircle(r.Context(), circleID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("circles.admin.approve"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("circle", circleID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after the circle approval commit succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toCircleSummary(saved))
	case errors.Is(err, api.ErrCircleNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing circle approval attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
	case errors.Is(err, api.ErrAlreadyReviewed):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for duplicate circle approval attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "circles.already_reviewed")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on circle approval storage failures.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	}
}

func (h Handlers) adminReject(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circleID := strings.TrimSpace(r.PathValue("circleId"))
	if circleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
		return
	}
	var in AdminRejectRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	saved, err := h.Store.RejectCircle(r.Context(), circleID, reason, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("circles.admin.reject"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("circle", circleID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after the circle rejection commit succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toCircleSummary(saved))
	case errors.Is(err, api.ErrCircleNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing circle rejection attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
	case errors.Is(err, api.ErrAlreadyReviewed):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for duplicate circle rejection attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "circles.already_reviewed")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on circle rejection storage failures.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	}
}
