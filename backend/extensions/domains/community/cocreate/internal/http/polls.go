package httpapi

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

const (
	maxPollTitleRunes       = 160
	maxPollDescriptionRunes = 1000
	maxPollOptionTextRunes  = 120
)

func (h Handlers) createPollImageUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "cocreate.upload_unavailable")
		return
	}
	var in imageUploadSessionRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	ct := strings.ToLower(strings.TrimSpace(in.ContentType))
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, ct) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	maxBytes := in.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultPollImageMax
	}
	if maxBytes > hardPollImageMax {
		maxBytes = hardPollImageMax
	}
	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, api.PurposePollImage, ct, maxBytes)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "cocreate.upload_unavailable")
		return
	}
	h.Responder.Created(w, r, uploadSessionDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: grant.ExpiresAt,
	})
}

func (h Handlers) createPoll(w http.ResponseWriter, r *http.Request, p access.Principal) {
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

	var in createPollRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}

	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	if title == "" || utf8.RuneCountInString(title) > maxPollTitleRunes || utf8.RuneCountInString(desc) > maxPollDescriptionRunes {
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

	mode, ok := api.NormalizeSelectionMode(in.SelectionMode)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	if len(in.Options) < 2 || len(in.Options) > cfg.MaxPollOptions {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}

	seenOptIDs := make(map[string]struct{}, len(in.Options))
	opts := make([]api.PollOption, 0, len(in.Options))
	for i, rawOpt := range in.Options {
		optText := strings.TrimSpace(rawOpt.Text)
		if optText == "" || utf8.RuneCountInString(optText) > maxPollOptionTextRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		optText, ok = h.filterText(r.Context(), optText)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
			return
		}
		optID := strings.TrimSpace(rawOpt.OptionID)
		if optID == "" {
			optID = "opt_" + strconv.Itoa(i+1)
		}
		if len(optID) > 64 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		if _, dup := seenOptIDs[optID]; dup {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		seenOptIDs[optID] = struct{}{}

		imgKey := strings.TrimSpace(rawOpt.ImageKey)
		if imgKey != "" && !objectstore.ValidObjectKey(imgKey) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		opts = append(opts, api.PollOption{
			OptionID: optID,
			Text:     optText,
			ImageKey: imgKey,
		})
	}

	minChoices := in.MinChoices
	maxChoices := in.MaxChoices
	if mode == api.SelectionModeSingle {
		if (minChoices != 0 && minChoices != 1) || (maxChoices != 0 && maxChoices != 1) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		minChoices = 1
		maxChoices = 1
	} else {
		if minChoices <= 0 {
			minChoices = 1
		}
		if maxChoices <= 0 {
			maxChoices = len(opts)
		}
		if minChoices > maxChoices || maxChoices > len(opts) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}

	now := h.nowMillis()
	if in.ClosesAt != 0 {
		maxClosesAt := now + int64(cfg.MaxPollDurationDays)*millisPerDay
		if in.ClosesAt <= now || in.ClosesAt > maxClosesAt {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
	}

	poll, err := h.Store.CreatePoll(r.Context(), api.CreatePollInput{
		CreatorAccountID:      p.AccountID,
		CreatorUID:            p.UID,
		Title:                 title,
		Description:           desc,
		SelectionMode:         mode,
		MinChoices:            minChoices,
		MaxChoices:            maxChoices,
		Options:               opts,
		Anonymous:             in.Anonymous,
		HideResultsBeforeVote: in.HideResultsBeforeVote,
		ClosesAt:              in.ClosesAt,
		Now:                   now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toPollDTO(poll, nil, p.AccountID, now))
}

func (h Handlers) listPolls(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && status != api.PollStatusOpen && status != api.PollStatusClosed {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	var creatorUID int64
	if rawUID := strings.TrimSpace(r.URL.Query().Get("creatorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid < 1 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		creatorUID = uid
	}
	rows, total, err := h.Store.ListPolls(r.Context(), api.ListPollsQuery{
		Status:     status,
		CreatorUID: creatorUID,
		Page:       pg.Page,
		PageSize:   pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	vID := viewerID(viewer)
	var votesByPoll map[string]api.PollVote
	if vID != "" && len(rows) > 0 {
		pollIDs := make([]string, len(rows))
		for i, row := range rows {
			pollIDs[i] = row.PollID
		}
		votesByPoll, _ = h.Store.BatchGetPollVotesByAccount(r.Context(), pollIDs, vID)
	}

	now := h.nowMillis()
	items := make([]pollDTO, len(rows))
	for i, row := range rows {
		var myVote *api.PollVote
		if v, ok := votesByPoll[row.PollID]; ok {
			vCopy := v
			myVote = &vCopy
		}
		items[i] = toPollDTO(row, myVote, vID, now)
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

func (h Handlers) getPoll(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	pollID := strings.TrimSpace(r.PathValue("pollId"))
	if pollID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	poll, err := h.Store.GetPoll(r.Context(), pollID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	vID := viewerID(viewer)
	var myVote *api.PollVote
	if vID != "" {
		if v, found, vErr := h.Store.GetPollVote(r.Context(), pollID, vID); vErr == nil && found {
			myVote = &v
		}
	}
	h.Responder.OK(w, r, toPollDTO(poll, myVote, vID, h.nowMillis()))
}

func (h Handlers) castPollVote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	pollID := strings.TrimSpace(r.PathValue("pollId"))
	if pollID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	var in castPollVoteRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	if len(in.OptionIDs) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	cleanIDs := make([]string, 0, len(in.OptionIDs))
	for _, id := range in.OptionIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		if !slices.Contains(cleanIDs, trimmed) {
			cleanIDs = append(cleanIDs, trimmed)
		}
	}

	now := h.nowMillis()
	poll, vote, err := h.Store.CastPollVote(r.Context(), api.CastVoteInput{
		PollID:    pollID,
		AccountID: p.AccountID,
		UID:       p.UID,
		OptionIDs: cleanIDs,
		Now:       now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toPollDTO(poll, &vote, p.AccountID, now))
}

func (h Handlers) closePoll(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	pollID := strings.TrimSpace(r.PathValue("pollId"))
	if pollID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	now := h.nowMillis()
	poll, err := h.Store.ClosePoll(r.Context(), pollID, p.AccountID, h.isAdminAccount(r.Context(), p.AccountID), now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditPollClose, p, audit.Allowed, audit.Ref("poll", poll.PollID))
	h.Responder.OK(w, r, toPollDTO(poll, nil, p.AccountID, now))
}

func (h Handlers) listPollVoters(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	pollID := strings.TrimSpace(r.PathValue("pollId"))
	if pollID == "" {
		h.writeErr(w, r, http.StatusNotFound, "cocreate.not_found")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListPollVoters(r.Context(), pollID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	accountIDs := make([]string, len(rows))
	for i, row := range rows {
		accountIDs[i] = row.AccountID
	}
	profiles := h.fetchProfileMap(r.Context(), accountIDs)
	items := make([]pollVoterDTO, len(rows))
	for i, row := range rows {
		var nickname, avatar string
		if card, ok := profiles[row.AccountID]; ok {
			nickname = card.Nickname
			avatar = card.Avatar
		}
		items[i] = pollVoterDTO{
			UID:       row.UID,
			Nickname:  nickname,
			Avatar:    avatar,
			OptionIDs: row.OptionIDs,
			VotedAt:   row.CreatedAt,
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
