package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/markdown"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
)

func validateTopics(raw []string) ([]string, bool) {
	if len(raw) > maxTopicsPerQuestion {
		return nil, false
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > maxTopicRunes {
			return nil, false
		}
		if !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	return out, true
}

func validateImageKeys(raw []string) ([]string, bool) {
	if len(raw) > maxImagesPerEntity {
		return nil, false
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > maxImageKeyLen {
			return nil, false
		}
		if !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	return out, true
}

func validateAndCanonicalizeTags(ctx context.Context, resolver TagResolver, raw []int64, maxTags int) ([]int64, string) {
	if len(raw) > maxTags {
		return nil, "qa.too_many_tags"
	}
	unique := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			return nil, "qa.invalid_input"
		}
		if !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 || resolver == nil {
		return unique, ""
	}
	canonical, err := resolver.CanonicalizeIDs(ctx, unique)
	if err != nil {
		return nil, "qa.service_unavailable"
	}
	out := make([]int64, 0, len(canonical))
	for _, id := range canonical {
		if id > 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(out) > maxTags {
		return nil, "qa.too_many_tags"
	}
	return out, ""
}

func (h Handlers) createQuestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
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

	var in CreateQuestionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	title := strings.TrimSpace(in.Title)
	titleLen := utf8.RuneCountInString(title)
	if titleLen < minTitleRunes || titleLen > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	title, titleAct := h.filterText(r.Context(), title)
	if titleAct == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
		return
	}

	bodyMD, bodyAct := h.filterText(r.Context(), in.BodyMarkdown)
	if bodyAct == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
		return
	}
	normMD, bodyHTML, mdErr := h.processor().Render(bodyMD, markdown.MaxQuestionBodyBytes)
	if mdErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}

	topics, ok := validateTopics(in.Topics)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	imageKeys, ok := validateImageKeys(in.ImageKeys)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	tagIDs, tagErrCode := validateAndCanonicalizeTags(r.Context(), h.Tags, in.TagIDs, cfg.MaxTagsPerQuestion)
	if tagErrCode != "" {
		status := http.StatusUnprocessableEntity
		if tagErrCode == "qa.service_unavailable" {
			status = http.StatusServiceUnavailable
		}
		h.writeErr(w, r, status, tagErrCode)
		return
	}

	if in.BountyCoins < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_bounty")
		return
	}
	var bountyTTL int
	if in.BountyCoins > 0 {
		if !cfg.BountyEnabled {
			h.writeErr(w, r, http.StatusForbidden, "qa.bounty_disabled")
			return
		}
		if in.BountyCoins < cfg.MinBountyCoins || in.BountyCoins > cfg.MaxBountyCoins {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_bounty")
			return
		}
		bountyTTL = in.BountyTTLHours
		if bountyTTL == 0 {
			bountyTTL = cfg.DefaultBountyTTLHours
		}
		if bountyTTL < 1 || bountyTTL > cfg.MaxBountyTTLHours {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_bounty")
			return
		}
	} else if in.BountyTTLHours != 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_bounty")
		return
	}

	created, err := h.bountyEngine().CreateQuestion(r.Context(), api.CreateQuestionInput{
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Title:           title,
		BodyMarkdown:    normMD,
		BodyHTML:        bodyHTML,
		Topics:          topics,
		TagIDs:          tagIDs,
		ImageKeys:       imageKeys,
		BountyCoins:     in.BountyCoins,
		Now:             h.nowMillis(),
	}, bountyTTL)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	if len(created.Topics) > 0 && h.Topics != nil {
		// Topic entity linking is best-effort and never invalidates a persisted question.
		_, _ = h.Topics.EnsureAndLinkWork(r.Context(), created.Topics, api.TopicWorkKindQuestion, created.QuestionID, p.AccountID, p.UID, 0, created.CreatedAt)
	}

	profiles := h.fetchProfileMap(r.Context(), []string{created.AuthorAccountID})
	tagCards := h.fetchTagCards(r.Context(), r, created.TagIDs)
	h.Responder.Created(w, r, toQuestionDetail(created, profiles, tagCards))
}

func (h Handlers) listQuestions(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	var subject admission.Subject
	if viewer != nil {
		subject = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, subject)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination", errs...)
		return
	}

	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = api.QuestionSortLatest
	}
	switch sortMode {
	case api.QuestionSortLatest, api.QuestionSortHot, api.QuestionSortBounty:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
		return
	}

	statusFilter := strings.ToLower(strings.TrimSpace(q.Get("status")))
	switch statusFilter {
	case "", api.QuestionStatusOpen, api.QuestionStatusResolved, api.QuestionStatusClosed:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
		return
	}

	topic := strings.TrimSpace(q.Get("topic"))
	if utf8.RuneCountInString(topic) > maxTopicRunes {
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

	var queryTagIDs []int64
	if rawTags := strings.TrimSpace(q.Get("tagIds")); rawTags != "" {
		parts := strings.Split(rawTags, ",")
		if len(parts) > 30 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
			return
		}
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			id, err := strconv.ParseInt(trimmed, 10, 64)
			if err != nil || id <= 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination")
				return
			}
			if !slices.Contains(queryTagIDs, id) {
				queryTagIDs = append(queryTagIDs, id)
			}
		}
		if len(queryTagIDs) > 0 && h.Tags != nil {
			expanded, err := h.Tags.ExpandQueryIDs(r.Context(), queryTagIDs, true)
			if err == nil && len(expanded) > 0 {
				queryTagIDs = expanded
			}
		}
	}

	var blockedAuthors []string
	var blockedTags []int64
	if viewer != nil && h.ContentPolicy != nil {
		if rules, err := h.ContentPolicy.ForAccount(r.Context(), viewer.AccountID); err == nil {
			for _, a := range rules.Authors {
				if a != nil && strings.TrimSpace(*a) != "" {
					blockedAuthors = append(blockedAuthors, strings.TrimSpace(*a))
				}
			}
			for _, t := range rules.Tags {
				if id := int64(t); id > 0 {
					blockedTags = append(blockedTags, id)
				}
			}
		}
	}

	rows, total, err := h.Store.ListQuestions(r.Context(), api.ListQuestionsQuery{
		Topic:          topic,
		TagIDs:         queryTagIDs,
		BountyOnly:     bountyOnly,
		Status:         statusFilter,
		AuthorUID:      authorUID,
		BlockedAuthors: blockedAuthors,
		BlockedTagIDs:  blockedTags,
		Sort:           sortMode,
		Page:           pg.Page,
		PageSize:       pg.PageSize,
	})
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

func (h Handlers) getQuestion(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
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
	// View counter increment is best-effort on reads.
	_ = h.Store.IncrementQuestionViews(r.Context(), question.QuestionID)
	question.ViewCount++

	profiles := h.fetchProfileMap(r.Context(), []string{question.AuthorAccountID})
	tagCards := h.fetchTagCards(r.Context(), r, question.TagIDs)
	h.Responder.OK(w, r, toQuestionDetail(question, profiles, tagCards))
}

func (h Handlers) updateQuestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "qa.feature_disabled")
		return
	}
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
	if question.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "qa.forbidden")
		return
	}

	var in UpdateQuestionRequest
	keys, ok := h.decodePatchWithKeys(w, r, &in)
	if !ok {
		return
	}
	_, in.TopicsSet = keys["topics"]
	_, in.TagIDsSet = keys["tagIds"]
	_, in.ImageKeysSet = keys["imageKeys"]

	patch := api.UpdateQuestionInput{
		QuestionID:   question.QuestionID,
		TopicsSet:    in.TopicsSet,
		TagIDsSet:    in.TagIDsSet,
		ImageKeysSet: in.ImageKeysSet,
		Now:          h.nowMillis(),
	}

	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		n := utf8.RuneCountInString(title)
		if n < minTitleRunes || n > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
			return
		}
		filtered, act := h.filterText(r.Context(), title)
		if act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
			return
		}
		patch.Title = &filtered
	}
	if in.BodyMarkdown != nil {
		filtered, act := h.filterText(r.Context(), *in.BodyMarkdown)
		if act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
			return
		}
		normMD, htmlOut, mdErr := h.processor().Render(filtered, markdown.MaxQuestionBodyBytes)
		if mdErr != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
			return
		}
		patch.BodyMarkdown = &normMD
		patch.BodyHTML = &htmlOut
	}
	if in.TopicsSet {
		topics, valid := validateTopics(in.Topics)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
			return
		}
		patch.Topics = topics
	}
	if in.TagIDsSet {
		tagIDs, code := validateAndCanonicalizeTags(r.Context(), h.Tags, in.TagIDs, cfg.MaxTagsPerQuestion)
		if code != "" {
			status := http.StatusUnprocessableEntity
			if code == "qa.service_unavailable" {
				status = http.StatusServiceUnavailable
			}
			h.writeErr(w, r, status, code)
			return
		}
		patch.TagIDs = tagIDs
	}
	if in.ImageKeysSet {
		imgs, valid := validateImageKeys(in.ImageKeys)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
			return
		}
		patch.ImageKeys = imgs
	}
	if in.Status != nil {
		nextStatus := strings.ToLower(strings.TrimSpace(*in.Status))
		if nextStatus != api.QuestionStatusOpen && nextStatus != api.QuestionStatusClosed {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
			return
		}
		patch.Status = &nextStatus
	}

	updated, err := h.Store.UpdateQuestion(r.Context(), patch)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if in.TopicsSet && len(updated.Topics) > 0 && h.Topics != nil {
		_, _ = h.Topics.EnsureAndLinkWork(r.Context(), updated.Topics, api.TopicWorkKindQuestion, updated.QuestionID, p.AccountID, p.UID, updated.AnswerCount, updated.CreatedAt)
	}

	profiles := h.fetchProfileMap(r.Context(), []string{updated.AuthorAccountID})
	tagCards := h.fetchTagCards(r.Context(), r, updated.TagIDs)
	h.Responder.OK(w, r, toQuestionDetail(updated, profiles, tagCards))
}

func (h Handlers) deleteQuestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	if question.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "qa.forbidden")
		return
	}
	if err := h.Store.DeleteQuestion(r.Context(), question.QuestionID, h.nowMillis()); err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) createSupplement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "qa.feature_disabled")
		return
	}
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
	if question.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "qa.forbidden")
		return
	}
	if question.Status == api.QuestionStatusClosed {
		h.writeErr(w, r, http.StatusConflict, "qa.question_closed")
		return
	}

	var in CreateSupplementRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	filtered, act := h.filterText(r.Context(), in.BodyMarkdown)
	if act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
		return
	}
	normMD, htmlOut, mdErr := h.processor().Render(filtered, markdown.MaxSupplementBodyBytes)
	if mdErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}

	_, supp, err := h.Store.AppendSupplement(r.Context(), api.AppendSupplementInput{
		QuestionID:   question.QuestionID,
		BodyMarkdown: normMD,
		BodyHTML:     htmlOut,
		Now:          h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	h.Responder.Created(w, r, QuestionSupplementDTO{
		SupplementID: supp.SupplementID,
		BodyMarkdown: supp.BodyMarkdown,
		BodyHTML:     supp.BodyHTML,
		CreatedAt:    formatMillis(supp.CreatedAt),
	})
}

func (h Handlers) checkInvitationPrivacy(ctx context.Context, inviterAccountID, inviteeAccountID string) (bool, error) {
	if h.Privacy == nil {
		return true, nil
	}
	priv, err := h.Privacy.InteractionPrivacy(ctx, inviteeAccountID)
	if err != nil {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(priv.AllowMention)) {
	case "none", "nobody":
		return false, nil
	case "followers":
		if h.Following == nil {
			return false, nil
		}
		return h.Following.IsFollowing(ctx, inviterAccountID, inviteeAccountID)
	case "mutual":
		if h.Mutual != nil {
			return h.Mutual.IsMutual(ctx, inviterAccountID, inviteeAccountID)
		}
		if h.Following == nil {
			return false, nil
		}
		ab, err := h.Following.IsFollowing(ctx, inviterAccountID, inviteeAccountID)
		if err != nil || !ab {
			return false, err
		}
		return h.Following.IsFollowing(ctx, inviteeAccountID, inviterAccountID)
	default:
		return true, nil
	}
}

func (h Handlers) createInvitation(w http.ResponseWriter, r *http.Request, p access.Principal) {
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

	var in CreateInvitationRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.InviteeUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	if in.InviteeUID == p.UID {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.cannot_invite_self")
		return
	}
	msg := strings.TrimSpace(in.Message)
	if utf8.RuneCountInString(msg) > maxInviteMessageRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
		return
	}
	if msg != "" {
		filtered, act := h.filterText(r.Context(), msg)
		if act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.content_blocked")
			return
		}
		msg = filtered
	}

	if h.Accounts == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "qa.service_unavailable")
		return
	}
	invitee, found, err := h.Accounts.ByUID(r.Context(), in.InviteeUID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "qa.service_unavailable")
		return
	}
	if !found || invitee.AccountID == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.invitee_not_found")
		return
	}
	if invitee.AccountID == p.AccountID {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.cannot_invite_self")
		return
	}

	if h.Blocking != nil {
		blocked, byOther, _, bErr := h.Blocking.BlockRelations(r.Context(), p.AccountID, invitee.AccountID, invitee.UID)
		if bErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "qa.service_unavailable")
			return
		}
		if blocked || byOther {
			h.writeErr(w, r, http.StatusForbidden, "qa.invitation_blocked")
			return
		}
	}

	privacyOK, privErr := h.checkInvitationPrivacy(r.Context(), p.AccountID, invitee.AccountID)
	if privErr != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "qa.service_unavailable")
		return
	}
	if !privacyOK {
		h.writeErr(w, r, http.StatusForbidden, "qa.invitation_privacy_denied")
		return
	}

	inv, err := h.Store.CreateInvitation(r.Context(), api.CreateInvitationInput{
		QuestionID:       question.QuestionID,
		InviterAccountID: p.AccountID,
		InviterUID:       p.UID,
		InviteeAccountID: invitee.AccountID,
		InviteeUID:       invitee.UID,
		Message:          msg,
		MaxPerQuestion:   cfg.MaxInvitationsPerQuestion,
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	if h.Notifications != nil {
		summary := msg
		if summary == "" {
			summary = question.Title
		}
		_ = h.Notifications.Notify(r.Context(), ports.NoticeEvent{
			RecipientAccountID: invitee.AccountID,
			Category:           "mention",
			EventType:          "mention",
			ActorAccountID:     p.AccountID,
			ActorUID:           p.UID,
			TargetKind:         api.TargetKindQuestion,
			TargetID:           question.QuestionID,
			Title:              question.Title,
			Summary:            summary,
			LinkPath:           "/questions/" + question.QuestionID,
			Priority:           "normal",
		})
	}

	profiles := h.fetchProfileMap(r.Context(), []string{inv.InviterAccountID, inv.InviteeAccountID})
	h.Responder.Created(w, r, toInvitationDTO(inv, profiles))
}

func (h Handlers) listInvitations(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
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

	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_pagination", errs...)
		return
	}

	rows, total, err := h.Store.ListInvitations(r.Context(), question.QuestionID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	accountIDs := make([]string, 0, len(rows)*2)
	for _, row := range rows {
		accountIDs = append(accountIDs, row.InviterAccountID, row.InviteeAccountID)
	}
	profiles := h.fetchProfileMap(r.Context(), accountIDs)
	items := make([]InvitationDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toInvitationDTO(row, profiles))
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

func (h Handlers) acceptAnswer(w http.ResponseWriter, r *http.Request, p access.Principal) {
	cfg := h.settings(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusForbidden, "qa.feature_disabled")
		return
	}
	qid := strings.TrimSpace(r.PathValue("questionId"))
	if qid == "" {
		h.writeErr(w, r, http.StatusNotFound, "qa.question_not_found")
		return
	}
	var in AcceptAnswerRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	answerID := strings.TrimSpace(in.AnswerID)
	if answerID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "qa.invalid_input")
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
	if question.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "qa.forbidden")
		return
	}

	answer, err := h.Store.GetAnswer(r.Context(), answerID)
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}
	if answer.Status != api.AnswerStatusActive || answer.QuestionID != question.QuestionID {
		h.writeErr(w, r, http.StatusNotFound, "qa.answer_not_found")
		return
	}

	updatedQ, updatedA, err := h.bountyEngine().AcceptAnswer(r.Context(), question, answer, h.nowMillis())
	if err != nil {
		h.writeMappedError(w, r, err)
		return
	}

	profiles := h.fetchProfileMap(r.Context(), []string{updatedQ.AuthorAccountID, updatedA.AuthorAccountID})
	tagCards := h.fetchTagCards(r.Context(), r, updatedQ.TagIDs)
	h.Responder.OK(w, r, AcceptAnswerResponseDTO{
		Question: toQuestionDetail(updatedQ, profiles, tagCards),
		Answer:   toAnswerDTO(updatedA, profiles, 0),
	})
}
