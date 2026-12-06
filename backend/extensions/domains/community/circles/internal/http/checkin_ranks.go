package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
)

func (h Handlers) checkIn(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if circle.Status != api.CircleStatusActive {
		h.writeErr(w, r, http.StatusConflict, "circles.not_active")
		return
	}
	nowTime := clock.Now(h.Clock).UTC()
	nowMillis := nowTime.UnixMilli()

	ban, hasBan, err := h.Store.ActiveBan(r.Context(), circle.CircleID, p.AccountID, nowMillis)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if hasBan && ban.Kind == api.BanKindBan {
		h.writeErr(w, r, http.StatusForbidden, "circles.member_banned")
		return
	}

	cfg := h.settings(r.Context())
	outcome, err := h.Store.CheckIn(r.Context(), api.CheckinInput{
		CircleID:           circle.CircleID,
		AccountID:          p.AccountID,
		UID:                p.UID,
		DayKey:             nowTime.Format("2006-01-02"),
		YesterdayKey:       nowTime.AddDate(0, 0, -1).Format("2006-01-02"),
		BaseExp:            cfg.DailyCheckinBaseExp,
		StreakBonusExp:     cfg.StreakBonusExp,
		MaxStreakBonusDays: cfg.MaxStreakBonusDays,
		DefaultLadder:      cfg.DefaultRankLadder,
		Now:                nowMillis,
	})
	switch {
	case errors.Is(err, api.ErrCircleNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
	case errors.Is(err, api.ErrNotMember):
		h.writeErr(w, r, http.StatusForbidden, "circles.membership_required")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.OK(w, r, toCheckinResultDTO(outcome))
	}
}

func (h Handlers) getRanks(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if !h.ensureReadableCircle(w, r, circle, viewer) {
		return
	}
	cfg := h.settings(r.Context())
	ladder := config.EffectiveLadder(circle.RankLadder, cfg.DefaultRankLadder)
	h.Responder.OK(w, r, RankLadderDTO{
		CircleID:   circle.CircleID,
		Customized: len(circle.RankLadder) > 0,
		Ranks:      toRankTierDTOs(ladder),
	})
}

func (h Handlers) updateRanks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleAdmin); !ok {
		return
	}
	var in UpdateRankLadderRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	ladder := fromRankTierDTOs(in.Ranks)
	for i := range ladder {
		title := strings.TrimSpace(ladder[i].Title)
		var act contentfilter.Action
		if title, act = h.filterText(r.Context(), title); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		ladder[i].Title = title
	}
	if !config.ValidateRankLadder(ladder) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	saved, err := h.Store.SetRankLadder(r.Context(), circle.CircleID, ladder, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrCircleNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.OK(w, r, RankLadderDTO{
			CircleID:   circle.CircleID,
			Customized: true,
			Ranks:      toRankTierDTOs(saved),
		})
	}
}
