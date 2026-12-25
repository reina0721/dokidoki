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
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

type adminQAStore interface {
	ListAdminQuestions(ctx context.Context, q api.ListQuestionsQuery, keyword string) ([]api.Question, int64, error)
}

func (h Handlers) adminListQuestions(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	switch status {
	case "", "all", api.QuestionStatusOpen, api.QuestionStatusResolved, api.QuestionStatusClosed, api.QuestionStatusDeleted:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
		return
	}
	var bountyOnly bool
	if rawBounty := strings.TrimSpace(q.Get("bountyOnly")); rawBounty != "" {
		parsed, err := strconv.ParseBool(rawBounty)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
			return
		}
		bountyOnly = parsed
	}
	var authorUID *int64
	if rawAuthor := strings.TrimSpace(q.Get("authorUid")); rawAuthor != "" {
		uid, err := strconv.ParseInt(rawAuthor, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
			return
		}
		authorUID = &uid
	}
	kw := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(kw) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}

	query := api.ListQuestionsQuery{
		Status:     status,
		BountyOnly: bountyOnly,
		AuthorUID:  authorUID,
		Page:       pg.Page,
		PageSize:   pg.PageSize,
	}
	var (
		rows  []api.Question
		total int64
		err   error
	)
	if adminStore, ok := h.Store.(adminQAStore); ok {
		rows, total, err = adminStore.ListAdminQuestions(r.Context(), query, kw)
	} else {
		rows, total, err = h.Store.ListQuestions(r.Context(), query)
	}
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	authorIDs := make([]string, 0, len(rows))
	allTagIDs := make([]int64, 0)
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorAccountID)
		allTagIDs = append(allTagIDs, row.TagIDs...)
	}
	profiles := h.fetchProfileMap(r.Context(), authorIDs)
	tagCards := h.fetchTagCards(r.Context(), r, allTagIDs)

	items := make([]QuestionSummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toQuestionSummary(row, profiles, tagCards))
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

func (h Handlers) adminDeleteQuestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	qid := strings.TrimSpace(r.PathValue("questionId"))
	if qid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.question_not_found")
		return
	}
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if utf8.RuneCountInString(reason) > maxCollapseReasonRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	if reason == "" {
		reason = "admin_takedown"
	}
	if err := h.Store.ModerationRemoveQuestion(r.Context(), qid, p.AccountID, reason, h.nowMillis()); err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	// Automatically refund any held bounty escrow associated with the removed question.
	_, _ = h.bountyEngine().ExpireQuestionBounty(r.Context(), qid)
	if h.Audit != nil {
		_ = h.Audit.Record(r.Context(), audit.Event{
			Action:  audit.Define("qa.admin.delete_question"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("question", qid),
			Outcome: audit.Succeeded,
		})
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminDeleteAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if utf8.RuneCountInString(reason) > maxCollapseReasonRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	if reason == "" {
		reason = "admin_takedown"
	}
	if err := h.Store.ModerationRemoveAnswer(r.Context(), aid, p.AccountID, reason, h.nowMillis()); err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if h.Audit != nil {
		_ = h.Audit.Record(r.Context(), audit.Event{
			Action:  audit.Define("qa.admin.delete_answer"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("answer", aid),
			Outcome: audit.Succeeded,
		})
	}
	h.Responder.NoContent(w, r)
}
