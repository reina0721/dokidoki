package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

const permCocreateModerate = "admin.moderation.cases.review"

var (
	auditAdminDeletePoll   = audit.Define("cocreate.admin.delete_poll")
	auditAdminDeleteDebate = audit.Define("cocreate.admin.delete_debate")
	auditAdminDeleteForm   = audit.Define("cocreate.admin.delete_form")
)

type adminCocreateStore interface {
	ListAdminPolls(ctx context.Context, status string, creatorUID int64, keyword string, page, pageSize int) ([]api.Poll, int64, error)
	DeletePollAdmin(ctx context.Context, pollID string) error
	ListAdminDebates(ctx context.Context, status string, creatorUID int64, keyword string, page, pageSize int) ([]api.Debate, int64, error)
	DeleteDebateAdmin(ctx context.Context, debateID string) error
	ListAdminForms(ctx context.Context, kind, status string, ownerUID int64, keyword string, page, pageSize int) ([]api.Form, int64, error)
	DeleteFormAdmin(ctx context.Context, formID string) error
}

func (h Handlers) adminListPolls(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.PollStatusOpen && status != api.PollStatusClosed {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	var creatorUID int64
	if rawUID := strings.TrimSpace(q.Get("creatorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid < 1 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		creatorUID = uid
	}
	kw := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(kw) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}

	var (
		rows  []api.Poll
		total int64
		err   error
	)
	if adminStore, ok := h.Store.(adminCocreateStore); ok {
		rows, total, err = adminStore.ListAdminPolls(r.Context(), status, creatorUID, kw, pg.Page, pg.PageSize)
	} else {
		rows, total, err = h.Store.ListPolls(r.Context(), api.ListPollsQuery{Status: status, CreatorUID: creatorUID, Page: pg.Page, PageSize: pg.PageSize})
	}
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	now := h.nowMillis()
	items := make([]pollDTO, len(rows))
	for i, row := range rows {
		items[i] = toPollDTO(row, nil, row.CreatorAccountID, now)
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total},
	})
}

func (h Handlers) adminDeletePoll(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pollID := strings.TrimSpace(r.PathValue("pollId"))
	if pollID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	adminStore, ok := h.Store.(adminCocreateStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "cocreate.service_unavailable")
		return
	}
	if err := adminStore.DeletePollAdmin(r.Context(), pollID); err != nil {
		h.recordAudit(r.Context(), auditAdminDeletePoll, p, audit.WriteFailure(err), audit.Ref("poll", pollID))
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAdminDeletePoll, p, audit.Succeeded, audit.Ref("poll", pollID))
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminListDebates(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.DebateStatusOpen && status != api.DebateStatusSettled {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	var creatorUID int64
	if rawUID := strings.TrimSpace(q.Get("creatorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid < 1 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		creatorUID = uid
	}
	kw := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(kw) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}

	var (
		rows  []api.Debate
		total int64
		err   error
	)
	if adminStore, ok := h.Store.(adminCocreateStore); ok {
		rows, total, err = adminStore.ListAdminDebates(r.Context(), status, creatorUID, kw, pg.Page, pg.PageSize)
	} else {
		rows, total, err = h.Store.ListDebates(r.Context(), api.ListDebatesQuery{Status: status, Page: pg.Page, PageSize: pg.PageSize})
	}
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	now := h.nowMillis()
	items := make([]debateDTO, len(rows))
	for i, row := range rows {
		items[i] = toDebateDTO(row, nil, now)
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total},
	})
}

func (h Handlers) adminDeleteDebate(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	adminStore, ok := h.Store.(adminCocreateStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "cocreate.service_unavailable")
		return
	}
	if err := adminStore.DeleteDebateAdmin(r.Context(), debateID); err != nil {
		h.recordAudit(r.Context(), auditAdminDeleteDebate, p, audit.WriteFailure(err), audit.Ref("debate", debateID))
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAdminDeleteDebate, p, audit.Succeeded, audit.Ref("debate", debateID))
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminListForms(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && kind != "all" && kind != api.FormKindQuestionnaire && kind != api.FormKindEventRegistration {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.FormStatusOpen && status != api.FormStatusClosed {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	var ownerUID int64
	if rawUID := strings.TrimSpace(q.Get("ownerUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid < 1 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		ownerUID = uid
	}
	kw := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(kw) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}

	var (
		rows  []api.Form
		total int64
		err   error
	)
	if adminStore, ok := h.Store.(adminCocreateStore); ok {
		rows, total, err = adminStore.ListAdminForms(r.Context(), kind, status, ownerUID, kw, pg.Page, pg.PageSize)
	} else {
		rows, total, err = h.Store.ListForms(r.Context(), api.ListFormsQuery{Kind: kind, Status: status, OwnerUID: ownerUID, Page: pg.Page, PageSize: pg.PageSize})
	}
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
		Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total},
	})
}

func (h Handlers) adminDeleteForm(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	formID := strings.TrimSpace(r.PathValue("formId"))
	if formID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	adminStore, ok := h.Store.(adminCocreateStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "cocreate.service_unavailable")
		return
	}
	if err := adminStore.DeleteFormAdmin(r.Context(), formID); err != nil {
		h.recordAudit(r.Context(), auditAdminDeleteForm, p, audit.WriteFailure(err), audit.Ref("form", formID))
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditAdminDeleteForm, p, audit.Succeeded, audit.Ref("form", formID))
	h.Responder.NoContent(w, r)
}
