package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

func (h Handlers) getMyGrowth(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	acct, err := h.Store.GetAccount(r.Context(), p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toGrowthAccountData(acct))
}

func (h Handlers) listMyExpLedger(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListExpLedger(r.Context(), api.ExpLedgerQuery{
		AccountID: p.AccountID,
		Action:    r.URL.Query().Get("action"),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toExpLedgerList(rows), &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) getUserLevel(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	acct, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	badge, err := h.Store.GetPublicLevel(r.Context(), acct.AccountID, acct.UID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var medal *EquippedMedalData
	if badge.EquippedMedal != nil {
		medal = &EquippedMedalData{
			CreatorAccountID: badge.EquippedMedal.CreatorAccountID,
			CreatorUID:       badge.EquippedMedal.CreatorUID,
			MedalName:        badge.EquippedMedal.MedalName,
			Level:            badge.EquippedMedal.Level,
			Intimacy:         badge.EquippedMedal.Intimacy,
			Active:           badge.EquippedMedal.Active,
		}
	}
	h.Responder.OK(w, r, PublicLevelData{
		UID:                badge.UID,
		Level:              badge.Level,
		TotalExp:           badge.TotalExp,
		IsFormalMember:     badge.IsFormalMember,
		UnlockedPartitions: badge.UnlockedPartitions,
		EquippedMedal:      medal,
	})
}

func (h Handlers) adminAdjustExp(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	var in AdminAdjustExpRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.Delta == 0 || in.Delta > api.MaxAdminExpDelta || in.Delta < -api.MaxAdminExpDelta {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	targetAcct, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		event := audit.Event{
			Action:  audit.Define("growth.exp.adjust"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.UID(uid),
			Outcome: audit.Denied,
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP response already written.
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	res, err := h.Store.AdminAdjustExp(r.Context(), api.AdminAdjustExpInput{
		TargetAccountID: targetAcct.AccountID,
		TargetUID:       targetAcct.UID,
		Delta:           in.Delta,
		Reason:          in.Reason,
		AdminAccountID:  p.AccountID,
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("growth.exp.adjust"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; committed EXP adjustment succeeded.
	h.Responder.OK(w, r, AdminAdjustExpData{
		AccountID:     res.AccountID,
		UID:           res.UID,
		Delta:         res.Delta,
		TotalExp:      res.TotalExp,
		PreviousLevel: res.PreviousLevel,
		Level:         res.Level,
		EventID:       res.EventID,
		Reason:        res.Reason,
		AdjustedAt:    res.AdjustedAt,
	})
}

func (h Handlers) createQuizSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateQuizSessionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	cat := api.NormalizeSlug(in.Category)
	if !api.ValidCategorySlug(cat) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_quiz_category")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	sess, err := h.Store.CreateQuizSession(r.Context(), p.AccountID, p.UID, cat, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toQuizSessionData(sess, true))
}

func (h Handlers) submitQuizSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	sessionID := strings.TrimSpace(r.PathValue("sessionId"))
	if sessionID == "" {
		h.writeErr(w, r, http.StatusNotFound, "growth.quiz_session_not_found")
		return
	}
	var in SubmitQuizRequest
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
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	answers := make([]api.QuizAnswerSubmission, 0, len(in.Answers))
	for _, a := range in.Answers {
		answers = append(answers, api.QuizAnswerSubmission{
			QuestionID:    a.QuestionID,
			SelectedIndex: a.SelectedIndex,
		})
	}
	res, err := h.Store.SubmitQuizSession(r.Context(), api.SubmitQuizInput{
		SessionID: sessionID,
		AccountID: p.AccountID,
		UID:       p.UID,
		Answers:   answers,
		Now:       clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, SubmitQuizData{
		Session:           toQuizSessionData(res.Session, false),
		PromotedFormal:    res.PromotedFormal,
		UnlockedPartition: res.UnlockedPartition,
		ExpAwarded:        res.ExpAwarded,
		TotalExp:          res.TotalExp,
		Level:             res.Level,
	})
}

func (h Handlers) listMyQuizHistory(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"startedAt"}, "startedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListQuizHistory(r.Context(), api.QuizHistoryQuery{
		AccountID: p.AccountID,
		Category:  r.URL.Query().Get("category"),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]QuizSessionData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toQuizSessionData(row, false))
	}
	h.Responder.OK(w, r, items, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminListQuizQuestions(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_pagination", errs...)
		return
	}
	var activePtr *bool
	if rawActive := strings.TrimSpace(r.URL.Query().Get("active")); rawActive != "" {
		parsed, err := strconv.ParseBool(rawActive)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "growth.invalid_input")
			return
		}
		activePtr = &parsed
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListQuizQuestions(r.Context(), api.ListQuizQuestionsQuery{
		Category: r.URL.Query().Get("category"),
		Active:   activePtr,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]AdminQuizQuestionData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAdminQuizQuestionData(row))
	}
	h.Responder.OK(w, r, items, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminCreateQuizQuestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateQuizQuestionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	q, err := h.Store.CreateQuizQuestion(r.Context(), api.CreateQuizQuestionInput{
		Category:     in.Category,
		Prompt:       in.Prompt,
		Options:      in.Options,
		CorrectIndex: in.CorrectIndex,
		Difficulty:   in.Difficulty,
		Active:       active,
		Now:          clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("growth.quiz_question.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("quiz_question", q.QuestionID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrInvalidQuizCategory) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; created question already committed.
	h.Responder.Created(w, r, toAdminQuizQuestionData(q))
}

func (h Handlers) adminUpdateQuizQuestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	qID := strings.TrimSpace(r.PathValue("questionId"))
	if qID == "" {
		h.writeErr(w, r, http.StatusNotFound, "growth.quiz_question_not_found")
		return
	}
	var in UpdateQuizQuestionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	q, err := h.Store.UpdateQuizQuestion(r.Context(), api.UpdateQuizQuestionInput{
		QuestionID:   qID,
		Category:     in.Category,
		Prompt:       in.Prompt,
		Options:      in.Options,
		OptionsSet:   in.Options != nil,
		CorrectIndex: in.CorrectIndex,
		Difficulty:   in.Difficulty,
		Active:       in.Active,
		Now:          clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("growth.quiz_question.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("quiz_question", qID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrInvalidQuizCategory) || errors.Is(err, api.ErrQuizQuestionNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; updated question already committed.
	h.Responder.OK(w, r, toAdminQuizQuestionData(q))
}

func (h Handlers) adminDeleteQuizQuestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	qID := strings.TrimSpace(r.PathValue("questionId"))
	if qID == "" {
		h.writeErr(w, r, http.StatusNotFound, "growth.quiz_question_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	err := h.Store.DeleteQuizQuestion(r.Context(), qID)
	event := audit.Event{
		Action:  audit.Define("growth.quiz_question.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("quiz_question", qID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrQuizQuestionNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; deleted question already committed.
	h.Responder.NoContent(w, r)
}
