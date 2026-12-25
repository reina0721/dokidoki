package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

func (h Handlers) createSupportTicket(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateSupportTicketRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	ticket, msg, err := h.Store.CreateSupportTicket(r.Context(), api.CreateSupportTicketInput{
		AccountID: p.AccountID,
		UID:       p.UID,
		Category:  in.Category,
		Subject:   in.Subject,
		Priority:  in.Priority,
		Body:      in.Body,
		Now:       h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, SupportTicketDetailData{
		Ticket:   toSupportTicketData(ticket, false),
		Messages: toSupportTicketMessagesData([]api.SupportTicketMessage{msg}, false),
	})
}

func (h Handlers) listMySupportTickets(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"updatedAt", "createdAt"}, "updatedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !api.ValidTicketStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListSupportTickets(r.Context(), api.ListSupportTicketsQuery{
		AccountID: p.AccountID,
		Status:    status,
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]SupportTicketData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSupportTicketData(row, false))
	}
	h.Responder.OK(w, r, items, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) getMySupportTicket(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ticketID := strings.TrimSpace(r.PathValue("ticketId"))
	if ticketID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.ticket_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	ticket, msgs, err := h.Store.GetSupportTicket(r.Context(), ticketID, false)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if ticket.AccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "operations.ticket_forbidden")
		return
	}
	h.Responder.OK(w, r, SupportTicketDetailData{
		Ticket:   toSupportTicketData(ticket, false),
		Messages: toSupportTicketMessagesData(msgs, false),
	})
}

func (h Handlers) replyMySupportTicket(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ticketID := strings.TrimSpace(r.PathValue("ticketId"))
	if ticketID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.ticket_not_found")
		return
	}
	var in UserTicketReplyRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	ticket, msg, err := h.Store.AddSupportTicketMessage(r.Context(), api.AddTicketMessageInput{
		TicketID:        ticketID,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		AuthorRole:      api.TicketAuthorUser,
		Body:            in.Body,
		InternalNote:    false,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, SupportTicketDetailData{
		Ticket:   toSupportTicketData(ticket, false),
		Messages: toSupportTicketMessagesData([]api.SupportTicketMessage{msg}, false),
	})
}

func (h Handlers) adminListSupportTickets(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"updatedAt", "createdAt"}, "updatedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !api.ValidTicketStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	if category != "" && !api.ValidTicketCategory(category) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	priority := strings.TrimSpace(r.URL.Query().Get("priority"))
	if priority != "" && !api.ValidTicketPriority(priority) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	var uidPtr *int64
	if rawUID := strings.TrimSpace(r.URL.Query().Get("uid")); rawUID != "" {
		parsed, parseErr := strconv.ParseInt(rawUID, 10, 64)
		if parseErr != nil || parsed <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
			return
		}
		uidPtr = &parsed
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListSupportTickets(r.Context(), api.ListSupportTicketsQuery{
		UID:      uidPtr,
		Query:    strings.TrimSpace(r.URL.Query().Get("q")),
		Status:   status,
		Category: category,
		Priority: priority,
		Assignee: strings.TrimSpace(r.URL.Query().Get("assignee")),
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]SupportTicketData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSupportTicketData(row, true))
	}
	h.Responder.OK(w, r, items, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) adminGetSupportTicket(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ticketID := strings.TrimSpace(r.PathValue("ticketId"))
	if ticketID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.ticket_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	ticket, msgs, err := h.Store.GetSupportTicket(r.Context(), ticketID, true)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, SupportTicketDetailData{
		Ticket:   toSupportTicketData(ticket, true),
		Messages: toSupportTicketMessagesData(msgs, true),
	})
}

func (h Handlers) adminUpdateSupportTicket(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ticketID := strings.TrimSpace(r.PathValue("ticketId"))
	if ticketID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.ticket_not_found")
		return
	}
	var in AdminUpdateTicketRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	updated, err := h.Store.UpdateSupportTicket(r.Context(), ticketID, api.UpdateSupportTicketPatch{
		Assignee:  in.Assignee,
		Status:    in.Status,
		Priority:  in.Priority,
		UpdatedAt: h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("operations.support_ticket.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("support_ticket", ticketID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrTicketNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; support ticket update already committed.
	h.Responder.OK(w, r, toSupportTicketData(updated, true))
}

func (h Handlers) adminReplySupportTicket(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ticketID := strings.TrimSpace(r.PathValue("ticketId"))
	if ticketID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.ticket_not_found")
		return
	}
	var in AdminTicketReplyRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	ticket, msg, err := h.Store.AddSupportTicketMessage(r.Context(), api.AddTicketMessageInput{
		TicketID:        ticketID,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		AuthorRole:      api.TicketAuthorStaff,
		Body:            in.Body,
		InternalNote:    in.InternalNote,
		NewStatus:       in.Status,
		Now:             h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("operations.support_ticket.reply"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("support_ticket", ticketID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrTicketNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; staff reply already committed.
	h.Responder.Created(w, r, SupportTicketDetailData{
		Ticket:   toSupportTicketData(ticket, true),
		Messages: toSupportTicketMessagesData([]api.SupportTicketMessage{msg}, true),
	})
}
