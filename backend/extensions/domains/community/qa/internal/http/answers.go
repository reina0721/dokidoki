package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/markdown"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
)

func (h Handlers) createAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "qa.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	qid := strings.TrimSpace(r.PathValue("questionId"))
	if qid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.question_not_found")
		return
	}
	question, err := h.Store.GetQuestion(r.Context(), qid)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if question.Status == api.QuestionStatusDeleted {
		h.writeErr(w, r, http.StatusNotFound, "qa.question_not_found")
		return
	}
	if question.Status == api.QuestionStatusClosed {
		h.writeErr(w, r, http.StatusConflict, "qa.question_closed")
		return
	}

	var in CreateAnswerRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	summary := strings.TrimSpace(in.ChangeSummary)
	if utf8.RuneCountInString(summary) > maxChangeSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	filtered, act := h.filterText(r.Context(), in.BodyMarkdown)
	if act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
		return
	}
	normMD, htmlOut, mdErr := h.processor().Render(filtered, markdown.MaxAnswerBodyBytes)
	if mdErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	imageKeys, ok := validateImageKeys(in.ImageKeys)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}

	created, err := h.Store.CreateAnswer(r.Context(), api.CreateAnswerInput{
		QuestionID:      question.QuestionID,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		BodyMarkdown:    normMD,
		BodyHTML:        htmlOut,
		ImageKeys:       imageKeys,
		ChangeSummary:   summary,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	if h.Notifications != nil && question.AuthorAccountID != "" && question.AuthorAccountID != p.AccountID {
		_ = h.Notifications.Notify(r.Context(), ports.NoticeEvent{
			RecipientAccountID: question.AuthorAccountID,
			Category:           "subscription",
			EventType:          "question_answer",
			ActorAccountID:     p.AccountID,
			ActorUID:           p.UID,
			TargetKind:         api.TargetKindQuestion,
			TargetID:           question.QuestionID,
			Title:              question.Title,
			Summary:            h.processor().PlainText(created.BodyHTML, 140),
			LinkPath:           "/questions/" + question.QuestionID + "#answer-" + created.AnswerID,
			Priority:           "normal",
		})
	}

	profiles := h.fetchProfileMap(r.Context(), []string{created.AuthorAccountID})
	h.Responder.Created(w, r, toAnswerDTO(created, profiles, 0))
}

func (h Handlers) listAnswers(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	qid := strings.TrimSpace(r.PathValue("questionId"))
	if qid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.question_not_found")
		return
	}
	question, err := h.Store.GetQuestion(r.Context(), qid)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if question.Status == api.QuestionStatusDeleted {
		h.writeErr(w, r, http.StatusNotFound, "qa.question_not_found")
		return
	}

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination", errs...)
		return
	}

	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = api.AnswerSortWeighted
	}
	switch sortMode {
	case api.AnswerSortWeighted, api.AnswerSortLatest, api.AnswerSortVotes:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
		return
	}

	includeCollapsed := false
	if rawInc := strings.TrimSpace(q.Get("includeCollapsed")); rawInc != "" {
		parsed, err := strconv.ParseBool(rawInc)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
			return
		}
		includeCollapsed = parsed
	}

	rows, total, err := h.Store.ListAnswers(r.Context(), api.ListAnswersQuery{
		QuestionID:       question.QuestionID,
		Sort:             sortMode,
		IncludeCollapsed: includeCollapsed,
		Page:             pg.Page,
		PageSize:         pg.PageSize,
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	authorIDs := make([]string, 0, len(rows))
	answerIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorAccountID)
		answerIDs = append(answerIDs, row.AnswerID)
	}
	profiles := h.fetchProfileMap(r.Context(), authorIDs)
	var viewerVotes map[string]int
	if viewer != nil && len(answerIDs) > 0 {
		if votes, vErr := h.Store.BatchGetViewerVotes(r.Context(), viewer.AccountID, answerIDs); vErr == nil {
			viewerVotes = votes
		}
	}

	items := make([]AnswerDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAnswerDTO(row, profiles, viewerVotes[row.AnswerID]))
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

func (h Handlers) getAnswer(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	ans, err := h.Store.GetAnswer(r.Context(), aid)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if ans.Status != api.AnswerStatusActive {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	var vote int
	if viewer != nil {
		if votes, vErr := h.Store.BatchGetViewerVotes(r.Context(), viewer.AccountID, []string{ans.AnswerID}); vErr == nil {
			vote = votes[ans.AnswerID]
		}
	}
	profiles := h.fetchProfileMap(r.Context(), []string{ans.AuthorAccountID})
	h.Responder.OK(w, r, toAnswerDTO(ans, profiles, vote))
}

func (h Handlers) updateAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "qa.feature_disabled")
		return
	}
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	ans, err := h.Store.GetAnswer(r.Context(), aid)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if ans.Status != api.AnswerStatusActive {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	if ans.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "qa.forbidden")
		return
	}

	var in UpdateAnswerRequest
	keys, ok := h.decodePatchWithKeys(w, r, &in)
	if !ok {
		return
	}
	_, in.ImageKeysSet = keys["imageKeys"]

	summary := strings.TrimSpace(in.ChangeSummary)
	if utf8.RuneCountInString(summary) > maxChangeSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	filtered, act := h.filterText(r.Context(), in.BodyMarkdown)
	if act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
		return
	}
	normMD, htmlOut, mdErr := h.processor().Render(filtered, markdown.MaxAnswerBodyBytes)
	if mdErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	var imageKeys []string
	if in.ImageKeysSet {
		var valid bool
		imageKeys, valid = validateImageKeys(in.ImageKeys)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
			return
		}
	}

	updated, _, err := h.Store.UpdateAnswer(r.Context(), api.UpdateAnswerInput{
		AnswerID:        ans.AnswerID,
		EditorAccountID: p.AccountID,
		EditorUID:       p.UID,
		BodyMarkdown:    normMD,
		BodyHTML:        htmlOut,
		ImageKeys:       imageKeys,
		ImageKeysSet:    in.ImageKeysSet,
		ChangeSummary:   summary,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	profiles := h.fetchProfileMap(r.Context(), []string{updated.AuthorAccountID})
	h.Responder.OK(w, r, toAnswerDTO(updated, profiles, 0))
}

func (h Handlers) deleteAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	ans, err := h.Store.GetAnswer(r.Context(), aid)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if ans.Status != api.AnswerStatusActive {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	if ans.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "qa.forbidden")
		return
	}
	if err := h.Store.DeleteAnswer(r.Context(), ans.AnswerID, h.nowMillis()); err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) listAnswerRevisions(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	ans, err := h.Store.GetAnswer(r.Context(), aid)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if ans.Status != api.AnswerStatusActive {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination", errs...)
		return
	}

	revs, total, err := h.Store.ListAnswerRevisions(r.Context(), ans.AnswerID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	editorIDs := make([]string, 0, len(revs))
	for _, rev := range revs {
		editorIDs = append(editorIDs, rev.EditorAccountID)
	}
	profiles := h.fetchProfileMap(r.Context(), editorIDs)
	items := make([]AnswerRevisionDTO, 0, len(revs))
	for _, rev := range revs {
		items = append(items, toAnswerRevisionDTO(rev, profiles))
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

func (h Handlers) voteAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "qa.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	var in VoteAnswerRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	var val int
	switch strings.ToLower(strings.TrimSpace(in.Vote)) {
	case api.VoteUp:
		val = 1
	case api.VoteDown:
		val = -1
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}

	out, err := h.Store.VoteAnswer(r.Context(), api.VoteAnswerInput{
		AnswerID:                aid,
		AccountID:               p.AccountID,
		Value:                   val,
		LowQualityMinDownvotes:  cfg.LowQualityMinDownvotes,
		LowQualityDownvoteRatio: cfg.LowQualityDownvoteRatio,
		Now:                     h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	h.Responder.OK(w, r, toVoteResultDTO(out))
}

func (h Handlers) unvoteAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "qa.feature_disabled")
		return
	}
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}

	out, err := h.Store.VoteAnswer(r.Context(), api.VoteAnswerInput{
		AnswerID:                aid,
		AccountID:               p.AccountID,
		Value:                   0,
		LowQualityMinDownvotes:  cfg.LowQualityMinDownvotes,
		LowQualityDownvoteRatio: cfg.LowQualityDownvoteRatio,
		Now:                     h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	h.Responder.OK(w, r, toVoteResultDTO(out))
}

func (h Handlers) adminCollapseAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	var in AdminCollapseAnswerRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxCollapseReasonRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	if reason == "" {
		reason = api.CollapseReasonModerator
	}

	cfg := h.settings(r.Context())
	ans, err := h.Store.SetAnswerCollapse(r.Context(), api.SetAnswerCollapseInput{
		AnswerID:                aid,
		Collapsed:               true,
		Reason:                  reason,
		ModeratorAccountID:      p.AccountID,
		LowQualityMinDownvotes:  cfg.LowQualityMinDownvotes,
		LowQualityDownvoteRatio: cfg.LowQualityDownvoteRatio,
		Now:                     h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	if h.Audit != nil {
		_ = h.Audit.Record(r.Context(), audit.Event{
			Action:  audit.Define("qa.admin.collapse"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("answer", ans.AnswerID),
			Outcome: audit.Succeeded,
		})
	}
	profiles := h.fetchProfileMap(r.Context(), []string{ans.AuthorAccountID})
	h.Responder.OK(w, r, toAnswerDTO(ans, profiles, 0))
}

func (h Handlers) adminUncollapseAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	aid := strings.TrimSpace(r.PathValue("answerId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}
	cfg := h.settings(r.Context())
	ans, err := h.Store.SetAnswerCollapse(r.Context(), api.SetAnswerCollapseInput{
		AnswerID:                aid,
		Collapsed:               false,
		ModeratorAccountID:      p.AccountID,
		LowQualityMinDownvotes:  cfg.LowQualityMinDownvotes,
		LowQualityDownvoteRatio: cfg.LowQualityDownvoteRatio,
		Now:                     h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	if h.Audit != nil {
		_ = h.Audit.Record(r.Context(), audit.Event{
			Action:  audit.Define("qa.admin.uncollapse"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("answer", ans.AnswerID),
			Outcome: audit.Succeeded,
		})
	}
	profiles := h.fetchProfileMap(r.Context(), []string{ans.AuthorAccountID})
	h.Responder.OK(w, r, toAnswerDTO(ans, profiles, 0))
}
