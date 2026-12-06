package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
)

func (h Handlers) joinCircle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if circle.Status != api.CircleStatusActive {
		h.writeErr(w, r, http.StatusConflict, "circles.not_active")
		return
	}
	now := h.nowMillis()
	ban, hasBan, err := h.Store.ActiveBan(r.Context(), circle.CircleID, p.AccountID, now)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if hasBan && ban.Kind == api.BanKindBan {
		h.writeErr(w, r, http.StatusForbidden, "circles.member_banned")
		return
	}
	if _, already, err := h.Store.GetMember(r.Context(), circle.CircleID, p.AccountID); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	} else if already {
		h.writeErr(w, r, http.StatusConflict, "circles.already_member")
		return
	}

	var in JoinCircleRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	cfg := h.settings(r.Context())
	ladder := config.EffectiveLadder(circle.RankLadder, cfg.DefaultRankLadder)

	switch circle.JoinMode {
	case api.JoinModeOpen:
		mem, err := h.Store.JoinDirect(r.Context(), circle.CircleID, p.AccountID, p.UID, ladder, now)
		if errors.Is(err, api.ErrAlreadyMember) {
			h.writeErr(w, r, http.StatusConflict, "circles.already_member")
			return
		}
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
			return
		}
		dto := toMemberDTO(mem, nil)
		h.Responder.OK(w, r, JoinCircleResultDTO{Joined: true, Status: "joined", Membership: &dto})

	case api.JoinModeQuiz:
		if len(circle.QuizQuestions) == 0 || len(in.Answers) != len(circle.QuizQuestions) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.quiz_failed", transport.FieldError{
				Field:   "answers",
				Code:    "circles.quiz_failed",
				Message: "quiz answers count mismatch",
			})
			return
		}
		score := 0
		for i, q := range circle.QuizQuestions {
			if in.Answers[i] == q.CorrectIndex {
				score++
			}
		}
		passScore := circle.QuizPassScore
		if passScore <= 0 {
			passScore = len(circle.QuizQuestions)
		}
		if score < passScore {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.quiz_failed", transport.FieldError{
				Field:   "answers",
				Code:    "circles.quiz_failed",
				Message: "quiz score below threshold",
				Params:  map[string]any{"score": score, "required": passScore},
			})
			return
		}
		mem, err := h.Store.JoinDirect(r.Context(), circle.CircleID, p.AccountID, p.UID, ladder, now)
		if errors.Is(err, api.ErrAlreadyMember) {
			h.writeErr(w, r, http.StatusConflict, "circles.already_member")
			return
		}
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
			return
		}
		dto := toMemberDTO(mem, nil)
		h.Responder.OK(w, r, JoinCircleResultDTO{Joined: true, Status: "joined", Membership: &dto})

	case api.JoinModeApplication:
		msg := strings.TrimSpace(in.Message)
		if msg == "" || utf8.RuneCountInString(msg) > maxPromptRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		if msg, act = h.filterText(r.Context(), msg); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		req, err := h.Store.CreateJoinRequest(r.Context(), api.CreateJoinRequestInput{
			CircleID:  circle.CircleID,
			AccountID: p.AccountID,
			UID:       p.UID,
			Message:   msg,
			Now:       now,
		})
		if errors.Is(err, api.ErrJoinRequestPending) {
			h.writeErr(w, r, http.StatusConflict, "circles.join_request_pending")
			return
		}
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
			return
		}
		dto := toJoinRequestDTO(req, nil)
		h.Responder.Created(w, r, JoinCircleResultDTO{Joined: false, Status: "pending", JoinRequest: &dto})

	case api.JoinModeInvitePrivate:
		code := strings.ToUpper(strings.TrimSpace(in.InviteCode))
		if code == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_invite")
			return
		}
		mem, err := h.Store.RedeemInviteAndJoin(r.Context(), circle.CircleID, code, p.AccountID, p.UID, ladder, now)
		switch {
		case errors.Is(err, api.ErrInvalidInvite):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_invite")
		case errors.Is(err, api.ErrAlreadyMember):
			h.writeErr(w, r, http.StatusConflict, "circles.already_member")
		case err != nil:
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		default:
			dto := toMemberDTO(mem, nil)
			h.Responder.OK(w, r, JoinCircleResultDTO{Joined: true, Status: "joined", Membership: &dto})
		}

	default:
		h.writeErr(w, r, http.StatusConflict, "circles.conflict")
	}
}

func (h Handlers) leaveCircle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	err := h.Store.LeaveCircle(r.Context(), circle.CircleID, p.AccountID, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrNotMember):
		h.writeErr(w, r, http.StatusNotFound, "circles.not_member")
	case errors.Is(err, api.ErrOwnerCannotLeave):
		h.writeErr(w, r, http.StatusConflict, "circles.owner_cannot_leave")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func (h Handlers) listJoinRequests(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.JoinRequestPending && status != api.JoinRequestApproved && status != api.JoinRequestRejected {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	rows, total, err := h.Store.ListJoinRequests(r.Context(), circle.CircleID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	accountIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		accountIDs = append(accountIDs, row.AccountID)
	}
	cards := h.fetchProfileMap(r.Context(), accountIDs)
	items := make([]JoinRequestDTO, 0, len(rows))
	for _, row := range rows {
		card, hasCard := cards[row.AccountID]
		items = append(items, toJoinRequestDTO(row, toAuthorCard(card, hasCard)))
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

func (h Handlers) approveJoinRequest(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	reqID := strings.TrimSpace(r.PathValue("requestId"))
	if reqID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.join_request_not_found")
		return
	}
	var in ReviewNoteRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		note = strings.TrimSpace(in.Reason)
	}
	if utf8.RuneCountInString(note) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	cfg := h.settings(r.Context())
	ladder := config.EffectiveLadder(circle.RankLadder, cfg.DefaultRankLadder)
	req, mem, err := h.Store.ApproveJoinRequest(r.Context(), circle.CircleID, reqID, p.AccountID, p.UID, note, ladder, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrJoinRequestNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.join_request_not_found")
	case errors.Is(err, api.ErrJoinRequestReviewed):
		h.writeErr(w, r, http.StatusConflict, "circles.join_request_reviewed")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		mDTO := toMemberDTO(mem, nil)
		rDTO := toJoinRequestDTO(req, nil)
		h.Responder.OK(w, r, JoinCircleResultDTO{Joined: true, Status: api.JoinRequestApproved, Membership: &mDTO, JoinRequest: &rDTO})
	}
}

func (h Handlers) rejectJoinRequest(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	reqID := strings.TrimSpace(r.PathValue("requestId"))
	if reqID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.join_request_not_found")
		return
	}
	var in ReviewNoteRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		note = strings.TrimSpace(in.Reason)
	}
	if utf8.RuneCountInString(note) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	req, err := h.Store.RejectJoinRequest(r.Context(), circle.CircleID, reqID, p.AccountID, p.UID, note, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrJoinRequestNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.join_request_not_found")
	case errors.Is(err, api.ErrJoinRequestReviewed):
		h.writeErr(w, r, http.StatusConflict, "circles.join_request_reviewed")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.OK(w, r, toJoinRequestDTO(req, nil))
	}
}

func (h Handlers) createInvite(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleAdmin); !ok {
		return
	}
	var in CreateInviteRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	if in.MaxUses < 0 || in.MaxUses > 10000 || in.ExpiresInHours < 0 || in.ExpiresInHours > 8760 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	now := h.nowMillis()
	var expiresAt int64
	if in.ExpiresInHours > 0 {
		expiresAt = now + int64(in.ExpiresInHours)*3600*1000
	}
	inv, err := h.Store.CreateInvite(r.Context(), api.CreateInviteInput{
		CircleID:         circle.CircleID,
		CreatorAccountID: p.AccountID,
		CreatorUID:       p.UID,
		Note:             note,
		MaxUses:          in.MaxUses,
		ExpiresAt:        expiresAt,
		Now:              now,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toInviteDTO(inv))
}

func (h Handlers) updateMemberRole(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	actor, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleAdmin)
	if !ok {
		return
	}
	targetUID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || targetUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_uid")
		return
	}
	var in UpdateRoleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	newRole := strings.ToLower(strings.TrimSpace(in.Role))
	if api.RoleRank(newRole) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}

	target, found, err := h.Store.GetMemberByUID(r.Context(), circle.CircleID, targetUID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "circles.not_member")
		return
	}
	if target.AccountID == p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
		return
	}

	actorRank := api.RoleRank(actor.Role)
	targetRank := api.RoleRank(target.Role)
	newRank := api.RoleRank(newRole)
	// Actor must strictly outrank target; non-owners cannot assign equal or higher roles.
	if actorRank <= targetRank {
		h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
		return
	}
	if actor.Role != api.RoleOwner && newRank >= actorRank {
		h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
		return
	}

	updated, err := h.Store.UpdateMemberRole(r.Context(), circle.CircleID, targetUID, newRole, p.AccountID, p.UID, reason, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrNotMember):
		h.writeErr(w, r, http.StatusNotFound, "circles.not_member")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{updated.AccountID})
		card, hasCard := cards[updated.AccountID]
		h.Responder.OK(w, r, toMemberDTO(updated, toAuthorCard(card, hasCard)))
	}
}

func (h Handlers) createBan(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	actor, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleModerator)
	if !ok {
		return
	}
	var in CreateBanRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.TargetUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_uid")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind != api.BanKindMute && kind != api.BanKindBan {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	if in.DurationHours < 0 || in.DurationHours > 87600 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}

	targetMem, isMem, err := h.Store.GetMemberByUID(r.Context(), circle.CircleID, in.TargetUID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	var targetAccountID string
	if isMem {
		targetAccountID = targetMem.AccountID
		if targetAccountID == p.AccountID || api.RoleRank(actor.Role) <= api.RoleRank(targetMem.Role) {
			h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
			return
		}
	} else {
		if h.Accounts == nil {
			h.writeErr(w, r, http.StatusNotFound, "circles.not_member")
			return
		}
		acc, found, err := h.Accounts.ByUID(r.Context(), in.TargetUID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "circles.not_member")
			return
		}
		if acc.AccountID == p.AccountID || acc.AccountID == circle.OwnerAccountID {
			h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
			return
		}
		targetAccountID = acc.AccountID
	}

	now := h.nowMillis()
	var expiresAt int64
	if in.DurationHours > 0 {
		expiresAt = now + int64(in.DurationHours)*3600*1000
	}
	ban, err := h.Store.UpsertBan(r.Context(), api.BanInput{
		CircleID:       circle.CircleID,
		TargetAccount:  targetAccountID,
		TargetUID:      in.TargetUID,
		Kind:           kind,
		Reason:         reason,
		ActorAccountID: p.AccountID,
		ActorUID:       p.UID,
		ExpiresAt:      expiresAt,
		Now:            now,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	cards := h.fetchProfileMap(r.Context(), []string{ban.AccountID})
	card, hasCard := cards[ban.AccountID]
	h.Responder.Created(w, r, toBanDTO(ban, toAuthorCard(card, hasCard)))
}

func (h Handlers) liftBan(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	targetUID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || targetUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_uid")
		return
	}
	var in ReviewNoteRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = strings.TrimSpace(in.Note)
	}
	err = h.Store.LiftBan(r.Context(), circle.CircleID, targetUID, p.AccountID, p.UID, reason, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrBanNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.ban_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func (h Handlers) listBans(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListBans(r.Context(), circle.CircleID, h.nowMillis(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.AccountID)
	}
	cards := h.fetchProfileMap(r.Context(), ids)
	items := make([]BanDTO, 0, len(rows))
	for _, row := range rows {
		card, hasCard := cards[row.AccountID]
		items = append(items, toBanDTO(row, toAuthorCard(card, hasCard)))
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

func (h Handlers) listModLogs(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if !h.ensureReadableCircle(w, r, circle, viewer) {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListModLogs(r.Context(), circle.CircleID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	actorIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		actorIDs = append(actorIDs, row.ActorAccountID)
	}
	cards := h.fetchProfileMap(r.Context(), actorIDs)
	items := make([]ModLogDTO, 0, len(rows))
	for _, row := range rows {
		card, hasCard := cards[row.ActorAccountID]
		items = append(items, toModLogDTO(row, toAuthorCard(card, hasCard)))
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
