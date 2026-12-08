package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

const (
	maxDebateTitleRunes       = 160
	maxDebateDescriptionRunes = 1000
	maxDebateLabelRunes       = 60
	maxDebateDanmakuRunes     = 100
	debateRoomPrefix          = "room:debate_"
	debateEventStanceScore    = "debate.stance_score"
	debateEventDanmaku        = "debate.danmaku"
)

var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (h Handlers) createDebate(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	var in createDebateRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	redLabel := strings.TrimSpace(in.RedLabel)
	blueLabel := strings.TrimSpace(in.BlueLabel)
	if title == "" || utf8.RuneCountInString(title) > maxDebateTitleRunes ||
		utf8.RuneCountInString(desc) > maxDebateDescriptionRunes ||
		redLabel == "" || utf8.RuneCountInString(redLabel) > maxDebateLabelRunes ||
		blueLabel == "" || utf8.RuneCountInString(blueLabel) > maxDebateLabelRunes {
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
	redLabel, ok = h.filterText(r.Context(), redLabel)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
		return
	}
	blueLabel, ok = h.filterText(r.Context(), blueLabel)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
		return
	}

	now := h.nowMillis()
	if in.ClosesAt != 0 && in.ClosesAt <= now {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}

	debate, err := h.Store.CreateDebate(r.Context(), api.CreateDebateInput{
		CreatorAccountID: p.AccountID,
		CreatorUID:       p.UID,
		Title:            title,
		Description:      desc,
		RedLabel:         redLabel,
		BlueLabel:        blueLabel,
		ClosesAt:         in.ClosesAt,
		Now:              now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toDebateDTO(debate, nil, now))
}

func (h Handlers) listDebates(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && status != api.DebateStatusOpen && status != api.DebateStatusClosed && status != api.DebateStatusSettled {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	rows, total, err := h.Store.ListDebates(r.Context(), api.ListDebatesQuery{
		Status:   status,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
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
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) getDebate(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	debate, err := h.Store.GetDebate(r.Context(), debateID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var myStance *api.DebateStance
	if vID := viewerID(viewer); vID != "" {
		if st, found, sErr := h.Store.GetDebateStance(r.Context(), debateID, vID); sErr == nil && found {
			myStance = &st
		}
	}
	h.Responder.OK(w, r, toDebateDTO(debate, myStance, h.nowMillis()))
}

func (h Handlers) settleDebate(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	var in settleDebateRequest
	if !h.decodeOptionalJSON(w, r, &in) {
		return
	}
	winner := ""
	if strings.TrimSpace(in.WinnerStance) != "" {
		var valid bool
		winner, valid = api.NormalizeWinnerStance(in.WinnerStance)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}

	now := h.nowMillis()
	debate, err := h.Store.SettleDebate(r.Context(), debateID, p.AccountID, h.isAdminAccount(r.Context(), p.AccountID), winner, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditDebateSettle, p, audit.Allowed, audit.Ref("debate", debate.DebateID))
	h.publishDebateScore(r.Context(), debate, now)
	h.Responder.OK(w, r, toDebateDTO(debate, nil, now))
}

func (h Handlers) pickDebateStance(w http.ResponseWriter, r *http.Request, p access.Principal) {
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

	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	var in pickDebateStanceRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	stance, valid := api.NormalizeStance(in.Stance)
	if !valid {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}

	now := h.nowMillis()
	res, err := h.Store.PickDebateStance(r.Context(), api.PickStanceInput{
		DebateID:        debateID,
		AccountID:       p.AccountID,
		UID:             p.UID,
		Stance:          stance,
		CooldownMinutes: cfg.DebateSwitchCooldownMinutes,
		Now:             now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if res.PreviousStance == "" || res.Switched {
		h.publishDebateScore(r.Context(), res.Debate, now)
	}
	h.Responder.OK(w, r, pickDebateStanceDTO{
		Debate:         toDebateDTO(res.Debate, &res.Stance, now),
		Stance:         res.Stance.Stance,
		Switched:       res.Switched,
		PreviousStance: res.PreviousStance,
		SwitchedAt:     res.Stance.SwitchedAt,
	})
}

func (h Handlers) listDebateComments(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	stanceParam := strings.TrimSpace(r.URL.Query().Get("stance"))
	stance := ""
	if stanceParam != "" {
		var valid bool
		stance, valid = api.NormalizeStance(stanceParam)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListDebateComments(r.Context(), debateID, stance, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	accountIDs := make([]string, len(rows))
	for i, row := range rows {
		accountIDs[i] = row.AccountID
	}
	profiles := h.fetchProfileMap(r.Context(), accountIDs)
	items := make([]debateCommentDTO, len(rows))
	for i, row := range rows {
		author := authorSummaryDTO{UID: row.UID}
		if card, ok := profiles[row.AccountID]; ok {
			author.Nickname = card.Nickname
			author.Avatar = card.Avatar
		}
		items[i] = debateCommentDTO{
			CommentID: row.CommentID,
			DebateID:  row.DebateID,
			Author:    author,
			Stance:    row.Stance,
			Body:      row.Body,
			CreatedAt: row.CreatedAt,
		}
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

func (h Handlers) createDebateComment(w http.ResponseWriter, r *http.Request, p access.Principal) {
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

	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	var in createDebateCommentRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	stance := ""
	if strings.TrimSpace(in.Stance) != "" {
		var valid bool
		stance, valid = api.NormalizeStance(in.Stance)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}
	body := strings.TrimSpace(in.Body)
	if body == "" || utf8.RuneCountInString(body) > cfg.MaxDebateCommentRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	body, ok = h.filterText(r.Context(), body)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
		return
	}

	comment, err := h.Store.CreateDebateComment(r.Context(), api.CreateDebateCommentInput{
		DebateID:  debateID,
		AccountID: p.AccountID,
		UID:       p.UID,
		Stance:    stance,
		Body:      body,
		Now:       h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	author := authorSummaryDTO{UID: p.UID}
	if profiles := h.fetchProfileMap(r.Context(), []string{p.AccountID}); profiles != nil {
		if card, ok := profiles[p.AccountID]; ok {
			author.Nickname = card.Nickname
			author.Avatar = card.Avatar
		}
	}
	h.Responder.Created(w, r, debateCommentDTO{
		CommentID: comment.CommentID,
		DebateID:  comment.DebateID,
		Author:    author,
		Stance:    comment.Stance,
		Body:      comment.Body,
		CreatedAt: comment.CreatedAt,
	})
}

func (h Handlers) listDebateDanmaku(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	stanceParam := strings.TrimSpace(r.URL.Query().Get("stance"))
	stance := ""
	if stanceParam != "" {
		var valid bool
		stance, valid = api.NormalizeStance(stanceParam)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}
	limit := 50
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v < 1 || v > 200 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination")
			return
		}
		limit = v
	}
	rows, err := h.Store.ListDebateDanmaku(r.Context(), debateID, stance, limit)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]debateDanmakuDTO, len(rows))
	for i, row := range rows {
		items[i] = debateDanmakuDTO{
			DanmakuID: row.DanmakuID,
			DebateID:  row.DebateID,
			UID:       row.UID,
			Stance:    row.Stance,
			Text:      row.Text,
			Color:     row.Color,
			CreatedAt: row.CreatedAt,
		}
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) createDebateDanmaku(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	debateID := strings.TrimSpace(r.PathValue("debateId"))
	if debateID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	var in createDebateDanmakuRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	stance := ""
	if strings.TrimSpace(in.Stance) != "" {
		var valid bool
		stance, valid = api.NormalizeStance(in.Stance)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > maxDebateDanmakuRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	text, ok = h.filterText(r.Context(), text)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
		return
	}
	color := strings.TrimSpace(in.Color)
	if color != "" && !hexColorRe.MatchString(color) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}

	now := h.nowMillis()
	dm, err := h.Store.CreateDebateDanmaku(r.Context(), api.CreateDebateDanmakuInput{
		DebateID:  debateID,
		AccountID: p.AccountID,
		UID:       p.UID,
		Stance:    stance,
		Text:      text,
		Color:     color,
		Now:       now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.publishDebateDanmaku(r.Context(), dm)
	h.Responder.Created(w, r, debateDanmakuDTO{
		DanmakuID: dm.DanmakuID,
		DebateID:  dm.DebateID,
		UID:       dm.UID,
		Stance:    dm.Stance,
		Text:      dm.Text,
		Color:     dm.Color,
		CreatedAt: dm.CreatedAt,
	})
}

func (h Handlers) publishDebateScore(ctx context.Context, d api.Debate, now int64) {
	if h.Realtime == nil {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"debateId":     d.DebateID,
		"redCount":     d.RedCount,
		"blueCount":    d.BlueCount,
		"status":       d.Status,
		"winnerStance": d.WinnerStance,
		"timestamp":    now,
	})
	if err != nil {
		return
	}
	// Realtime fan-out is best-effort after durable debate state transition.
	_ = realtime.PublishRoom(ctx, h.Realtime, debateRoomPrefix+d.DebateID, debateEventStanceScore, payload)
}

func (h Handlers) publishDebateDanmaku(ctx context.Context, dm api.DebateDanmaku) {
	if h.Realtime == nil {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"danmakuId": dm.DanmakuID,
		"debateId":  dm.DebateID,
		"uid":       dm.UID,
		"stance":    dm.Stance,
		"text":      dm.Text,
		"color":     dm.Color,
		"createdAt": dm.CreatedAt,
	})
	if err != nil {
		return
	}
	// Realtime fan-out is best-effort after durable debate danmaku persistence.
	_ = realtime.PublishRoom(ctx, h.Realtime, debateRoomPrefix+dm.DebateID, debateEventDanmaku, payload)
}
