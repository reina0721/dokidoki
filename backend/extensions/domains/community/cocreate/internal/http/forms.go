package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/formval"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/worker"
)

const (
	maxFormTitleRunes       = 160
	maxFormDescriptionRunes = 2000
	maxFormQuotaCap         = 1000000
)

func (h Handlers) createForm(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.ensureEnabled(w, r)
	if !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	var in createFormRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	kind, validKind := api.NormalizeFormKind(in.Kind)
	if !validKind {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	if title == "" || utf8.RuneCountInString(title) > maxFormTitleRunes || utf8.RuneCountInString(desc) > maxFormDescriptionRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	title, ok = h.filterText(r.Context(), title)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
		return
	}
	if desc != "" {
		desc, ok = h.filterText(r.Context(), desc)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
			return
		}
	}
	if in.MaxQuota < 0 || in.MaxQuota > maxFormQuotaCap {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	if in.OpensAt > 0 && in.ClosesAt > 0 && in.ClosesAt <= in.OpensAt {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	questions, issues := formval.ValidateQuestions(fromFormQuestionDTOs(in.Questions), cfg.MaxFormQuestions)
	if len(issues) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input", toFieldErrors(issues)...)
		return
	}

	now := h.nowMillis()
	form, err := h.Store.CreateForm(r.Context(), api.CreateFormInput{
		OwnerAccountID: p.AccountID,
		OwnerUID:       p.UID,
		Kind:           kind,
		Title:          title,
		Description:    desc,
		Questions:      questions,
		MaxQuota:       in.MaxQuota,
		OnePerUser:     in.OnePerUser || kind == api.FormKindEventRegistration,
		OpensAt:        in.OpensAt,
		ClosesAt:       in.ClosesAt,
		Now:            now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toFormDTO(form, nil, now))
}

func (h Handlers) listForms(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	kindParam := strings.TrimSpace(r.URL.Query().Get("kind"))
	kind := ""
	if kindParam != "" {
		var valid bool
		kind, valid = api.NormalizeFormKind(kindParam)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && status != api.FormStatusOpen && status != api.FormStatusClosed {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	var ownerUID int64
	if rawUID := strings.TrimSpace(r.URL.Query().Get("ownerUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid < 1 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		ownerUID = uid
	}
	rows, total, err := h.Store.ListForms(r.Context(), api.ListFormsQuery{
		Kind:     kind,
		Status:   status,
		OwnerUID: ownerUID,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	now := h.nowMillis()
	items := make([]formDTO, len(rows))
	for i, row := range rows {
		items[i] = toFormDTO(row, nil, now)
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

func (h Handlers) getForm(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	form, err := h.Store.GetForm(r.Context(), formID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var mySub *api.FormSubmission
	if vID := viewerID(viewer); vID != "" {
		if sub, found, sErr := h.Store.GetActiveFormSubmission(r.Context(), formID, vID); sErr == nil && found {
			mySub = &sub
		}
	}
	h.Responder.OK(w, r, toFormDTO(form, mySub, h.nowMillis()))
}

func (h Handlers) patchForm(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.ensureEnabled(w, r)
	if !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	var in patchFormRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	patch := api.PatchFormInput{
		FormID:         formID,
		ActorAccountID: p.AccountID,
		IsAdmin:        h.isAdminAccount(r.Context(), p.AccountID),
		OpensAt:        in.OpensAt,
		ClosesAt:       in.ClosesAt,
		Now:            h.nowMillis(),
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > maxFormTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		t, ok = h.filterText(r.Context(), t)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
			return
		}
		patch.Title = &t
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > maxFormDescriptionRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		if d != "" {
			d, ok = h.filterText(r.Context(), d)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
				return
			}
		}
		patch.Description = &d
	}
	if in.MaxQuota != nil {
		if *in.MaxQuota < 0 || *in.MaxQuota > maxFormQuotaCap {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		patch.MaxQuota = in.MaxQuota
	}
	if in.Questions != nil {
		qs, issues := formval.ValidateQuestions(fromFormQuestionDTOs(*in.Questions), cfg.MaxFormQuestions)
		if len(issues) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input", toFieldErrors(issues)...)
			return
		}
		patch.Questions = qs
		patch.QuestionsSet = true
	}

	form, err := h.Store.PatchForm(r.Context(), patch)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toFormDTO(form, nil, patch.Now))
}

func (h Handlers) closeForm(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	now := h.nowMillis()
	form, err := h.Store.CloseForm(r.Context(), formID, p.AccountID, h.isAdminAccount(r.Context(), p.AccountID), now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditFormClose, p, audit.Allowed, audit.Ref("form", form.FormID))
	h.Responder.OK(w, r, toFormDTO(form, nil, now))
}

func (h Handlers) submitForm(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	var in submitFormRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	form, err := h.Store.GetForm(r.Context(), formID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	normalized, issues := formval.ValidateAnswers(form.Questions, in.Answers)
	if len(issues) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.form_invalid_answers", toFieldErrors(issues)...)
		return
	}

	now := h.nowMillis()
	updatedForm, sub, err := h.Store.SubmitForm(r.Context(), api.SubmitFormInput{
		FormID:    formID,
		AccountID: p.AccountID,
		UID:       p.UID,
		Answers:   normalized,
		Now:       now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, formSubmitResponseDTO{
		Form:       toFormDTO(updatedForm, &sub, now),
		Submission: toFormSubmissionDTO(sub, ""),
	})
}

func (h Handlers) listFormSubmissions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	form, err := h.Store.GetForm(r.Context(), formID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if form.OwnerAccountID != p.AccountID && !h.isAdminAccount(r.Context(), p.AccountID) {
		h.writeErr(w, r, http.StatusForbidden, "cocreate.forbidden")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && status != api.SubmissionStatusSubmitted && status != api.SubmissionStatusCanceled {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	rows, total, err := h.Store.ListFormSubmissions(r.Context(), formID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	accountIDs := make([]string, len(rows))
	for i, row := range rows {
		accountIDs[i] = row.AccountID
	}
	profiles := h.fetchProfileMap(r.Context(), accountIDs)
	items := make([]formSubmissionDTO, len(rows))
	for i, row := range rows {
		var nickname string
		if card, ok := profiles[row.AccountID]; ok {
			nickname = card.Nickname
		}
		items[i] = toFormSubmissionDTO(row, nickname)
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

func (h Handlers) cancelMyFormSubmission(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	now := h.nowMillis()
	form, canceled, err := h.Store.CancelFormSubmission(r.Context(), formID, p.AccountID, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, formSubmitResponseDTO{
		Form:       toFormDTO(form, nil, now),
		Submission: toFormSubmissionDTO(canceled, ""),
	})
}

func (h Handlers) createFormExport(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	form, err := h.Store.GetForm(r.Context(), formID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	// CSV export is strictly owner-only.
	if form.OwnerAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "cocreate.forbidden")
		return
	}

	now := h.nowMillis()
	rec, err := h.Store.CreateFormExport(r.Context(), formID, p.AccountID, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if h.Jobs != nil {
		rawPayload, mErr := json.Marshal(worker.ExportJobPayload{ExportID: rec.ExportID})
		if mErr == nil {
			jobID, jErr := h.Jobs.Enqueue(r.Context(), jobs.Request{
				Queue:       jobs.QueueHeavy,
				Kind:        api.JobKindExportFormCSV,
				DedupeKey:   "cocreate-form-export:" + rec.ExportID,
				Payload:     rawPayload,
				MaxAttempts: 3,
			})
			if jErr == nil && jobID != "" {
				_ = h.Store.SetFormExportJob(r.Context(), rec.ExportID, jobID, now)
				rec.JobID = jobID
			}
		}
	}
	h.recordAudit(r.Context(), auditFormExport, p, audit.Allowed, audit.Ref("form_export", rec.ExportID))
	h.Responder.Created(w, r, toFormExportDTO(rec, "", ""))
}

func (h Handlers) getFormExport(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	formID := strings.TrimSpace(r.PathValue("formId"))
	exportID := strings.TrimSpace(r.PathValue("exportId"))
	if formID == "" || exportID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	form, err := h.Store.GetForm(r.Context(), formID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	// Strictly owner-only download access.
	if form.OwnerAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "cocreate.forbidden")
		return
	}
	rec, err := h.Store.GetFormExport(r.Context(), formID, exportID, p.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	var downloadURL, expiresAt string
	if rec.Status == api.ExportStatusCompleted && rec.ObjectKey != "" && h.Objects != nil {
		cfg := h.settings(r.Context())
		grant, pErr := h.Objects.PresignGet(r.Context(), objectstore.PresignInput{
			Key:                rec.ObjectKey,
			Expires:            time.Duration(cfg.CSVExportTTLSeconds) * time.Second,
			ContentType:        rec.ContentType,
			ContentDisposition: fmt.Sprintf(`attachment; filename="form-%s.csv"`, sanitizeFilenameSegment(rec.FormID)),
		})
		if pErr == nil {
			downloadURL = grant.URL
			if !grant.ExpiresAt.IsZero() {
				expiresAt = grant.ExpiresAt.UTC().Format(time.RFC3339)
			}
		}
	}
	h.Responder.OK(w, r, toFormExportDTO(rec, downloadURL, expiresAt))
}

func toFieldErrors(issues []formval.ValidationIssue) []transport.FieldError {
	out := make([]transport.FieldError, len(issues))
	for i, iss := range issues {
		code := iss.Code
		if code == "" {
			code = "invalid"
		}
		out[i] = transport.FieldError{
			Field: iss.Field,
			Code:  code,
		}
	}
	return out
}

func sanitizeFilenameSegment(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "export"
	}
	return b.String()
}
