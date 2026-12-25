package httpapi

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

func (h Handlers) adminListWorks(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	q := r.URL.Query()
	pageCfg, pageErrs := transport.ParseOffsetPage(q, 20, 100, nil, "", "desc")
	if len(pageErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", pageErrs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.StatusPending && status != api.StatusPublished && status != api.StatusRejected && status != api.StatusArchived {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "status", Code: "validation.invalid_enum", Message: "invalid status filter",
		})
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !api.ValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "kind", Code: "validation.invalid_enum", Message: "invalid kind filter",
		})
		return
	}
	sensitivity := strings.ToLower(strings.TrimSpace(q.Get("sensitivity")))
	if sensitivity != "" && !api.ValidSensitivityRating(sensitivity) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "sensitivity", Code: "validation.invalid_enum", Message: "invalid sensitivity filter",
		})
		return
	}
	var authorUID *int64
	if rawUID := strings.TrimSpace(q.Get("authorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "authorUid", Code: "validation.invalid_format", Message: "authorUid must be a positive integer",
			})
			return
		}
		authorUID = &uid
	}
	kw := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(kw) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "q", Code: "validation.invalid_length", Message: "q exceeds maximum length",
		})
		return
	}

	items, total, err := h.Store.ListAdminWorks(r.Context(), api.AdminListQuery{
		Status:      status,
		Kind:        kind,
		Sensitivity: sensitivity,
		AuthorUID:   authorUID,
		Query:       kw,
		Page:        pageCfg.Page,
		PageSize:    pageCfg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}

	var authorIDs []string
	var allTagIDs []int64
	for _, it := range items {
		authorIDs = append(authorIDs, it.AuthorAccountID)
		allTagIDs = append(allTagIDs, it.TagIDs...)
	}
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, authorIDs, allTagIDs)
	dtos := make([]VisualWorkDTO, 0, len(items))
	for _, it := range items {
		dtos = append(dtos, toWorkDTO(it, authors, tags))
	}

	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, dtos, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pageCfg.Page,
			PageSize: pageCfg.PageSize,
			Total:    total,
			HasMore:  int64(pageCfg.Page)*int64(pageCfg.PageSize) < total,
		},
	})
}

func (h Handlers) adminApproveWork(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	workID := strings.TrimSpace(r.PathValue("workId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}

	var req AdminApproveRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1)) // Drain optional empty body cleanly.
	}

	var ageRating *string
	if req.AgeRating != nil {
		ar, ok := validateAgeRating(*req.AgeRating)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "ageRating", Code: "validation.invalid_enum", Message: "invalid ageRating",
			})
			return
		}
		ageRating = &ar
	}

	updated, err := h.Store.ApproveWork(r.Context(), api.ApproveInput{
		WorkID:            workID,
		AgeRating:         ageRating,
		YouthPoolApproved: req.YouthPoolApproved,
		Now:               h.nowMillis(),
	})
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  actionAdminApprove,
			Actor:   audit.UUID(principal.AccountID),
			Object:  audit.Ref("visual_work", workID),
			Outcome: audit.WriteFailure(err),
		}) // Best-effort audit on failed moderation approval.
		h.writeStoreErr(w, r, err)
		return
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  actionAdminApprove,
		Actor:   audit.UUID(principal.AccountID),
		Object:  audit.Ref("visual_work", updated.WorkID),
		Outcome: audit.Succeeded,
	}) // Best-effort audit on moderation approval.

	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{updated.AuthorAccountID}, updated.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toWorkDTO(updated, authors, tags))
}

func (h Handlers) adminRejectWork(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	workID := strings.TrimSpace(r.PathValue("workId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}
	var req AdminRejectRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxRejectReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "reason", Code: "validation.invalid_length", Message: "reason is required and bounded",
		})
		return
	}

	updated, err := h.Store.RejectWork(r.Context(), api.RejectInput{
		WorkID: workID,
		Reason: reason,
		Now:    h.nowMillis(),
	})
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  actionAdminReject,
			Actor:   audit.UUID(principal.AccountID),
			Object:  audit.Ref("visual_work", workID),
			Outcome: audit.WriteFailure(err),
		}) // Best-effort audit on failed moderation rejection.
		h.writeStoreErr(w, r, err)
		return
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  actionAdminReject,
		Actor:   audit.UUID(principal.AccountID),
		Object:  audit.Ref("visual_work", updated.WorkID),
		Outcome: audit.Succeeded,
	}) // Best-effort audit on moderation rejection.

	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{updated.AuthorAccountID}, updated.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toWorkDTO(updated, authors, tags))
}

func (h Handlers) adminDeleteWork(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	workID := strings.TrimSpace(r.PathValue("workId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}
	err := h.Store.DeleteWork(r.Context(), workID, principal.AccountID, true, h.nowMillis())
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  actionAdminDelete,
			Actor:   audit.UUID(principal.AccountID),
			Object:  audit.Ref("visual_work", workID),
			Outcome: audit.WriteFailure(err),
		}) // Best-effort audit on failed administrative archive.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  actionAdminDelete,
		Actor:   audit.UUID(principal.AccountID),
		Object:  audit.Ref("visual_work", workID),
		Outcome: audit.Succeeded,
	}) // Best-effort audit on administrative archive.
	h.Responder.NoContent(w, r)
}
