package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

func (h Handlers) checkIn(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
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
	res, err := h.Store.CheckIn(r.Context(), p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, CheckinData{
		DayKey:           res.DayKey,
		AlreadyCheckedIn: res.AlreadyCheckedIn,
		CurrentStreak:    res.CurrentStreak,
		LongestStreak:    res.LongestStreak,
		ExpAwarded:       res.ExpAwarded,
		MilestoneExp:     res.MilestoneExp,
		CoinsAwarded:     res.CoinsAwarded,
		MilestoneCoins:   res.MilestoneCoins,
		TotalExp:         res.TotalExp,
		Level:            res.Level,
		CoinBalance:      res.CoinBalance,
	})
}

func (h Handlers) retroactiveCheckIn(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in RetroactiveCheckinRequest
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
	res, err := h.Store.RetroactiveCheckIn(r.Context(), api.RetroactiveCheckinInput{
		AccountID:     p.AccountID,
		UID:           p.UID,
		DayKey:        in.DayKey,
		PaymentMethod: in.PaymentMethod,
		Now:           clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, RetroactiveCheckinData{
		DayKey:           res.DayKey,
		PaidWith:         res.PaidWith,
		CoinsSpent:       res.CoinsSpent,
		RetroactiveCards: res.RetroactiveCards,
		CurrentStreak:    res.CurrentStreak,
		LongestStreak:    res.LongestStreak,
		ExpAwarded:       res.ExpAwarded,
		TotalExp:         res.TotalExp,
		Level:            res.Level,
		CoinBalance:      res.CoinBalance,
	})
}

func (h Handlers) getCheckinCalendar(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	cal, err := h.Store.GetCheckinCalendar(r.Context(), p.AccountID, r.URL.Query().Get("month"), clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	recs := make([]CheckinCalendarRecordData, 0, len(cal.Records))
	for _, rec := range cal.Records {
		recs = append(recs, CheckinCalendarRecordData{
			DayKey:       rec.DayKey,
			Retroactive:  rec.Retroactive,
			StreakAfter:  rec.StreakAfter,
			ExpAwarded:   rec.ExpAwarded,
			CoinsAwarded: rec.CoinsAwarded,
			CreatedAt:    rec.CreatedAt,
		})
	}
	h.Responder.OK(w, r, CheckinCalendarData{
		Month:            cal.Month,
		Records:          recs,
		CurrentStreak:    cal.CurrentStreak,
		LongestStreak:    cal.LongestStreak,
		RetroactiveCards: cal.RetroactiveCards,
		CheckedInToday:   cal.CheckedInToday,
	})
}

func (h Handlers) listMyTasks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	rows, err := h.Store.ListMyTasks(r.Context(), p.AccountID, r.URL.Query().Get("kind"), clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toTaskProgressList(rows))
}

func (h Handlers) recordTaskProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in RecordTaskProgressRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	rows, err := h.Store.RecordTaskProgress(r.Context(), api.RecordTaskProgressInput{
		AccountID: p.AccountID,
		ActionKey: in.ActionKey,
		TaskID:    in.TaskID,
		Delta:     in.Delta,
		Now:       clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toTaskProgressList(rows))
}

func (h Handlers) claimTask(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	taskID := strings.TrimSpace(r.PathValue("taskId"))
	if taskID == "" {
		h.writeErr(w, r, http.StatusNotFound, "growth.task_not_found")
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
	res, err := h.Store.ClaimTaskReward(r.Context(), p.AccountID, p.UID, taskID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, ClaimTaskData{
		TaskID:       res.TaskID,
		PeriodKey:    res.PeriodKey,
		ExpAwarded:   res.ExpAwarded,
		CoinsAwarded: res.CoinsAwarded,
		TotalExp:     res.TotalExp,
		Level:        res.Level,
		CoinBalance:  res.CoinBalance,
	})
}

func (h Handlers) adminListTasks(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	defs, err := h.Store.ListTaskDefs(r.Context(), r.URL.Query().Get("kind"), false)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]TaskDefData, 0, len(defs))
	for _, d := range defs {
		items = append(items, toTaskDefData(d))
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) adminCreateTask(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateTaskDefRequest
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
	def, err := h.Store.CreateTaskDef(r.Context(), api.CreateTaskDefInput{
		TaskID:      in.TaskID,
		Kind:        in.Kind,
		Title:       in.Title,
		Description: in.Description,
		ActionKey:   in.ActionKey,
		TargetCount: in.TargetCount,
		ExpReward:   in.ExpReward,
		CoinReward:  in.CoinReward,
		Active:      active,
		Now:         clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("growth.task.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("task", def.TaskID),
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
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; created task already committed.
	h.Responder.Created(w, r, toTaskDefData(def))
}

func (h Handlers) adminUpdateTask(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	taskID := strings.TrimSpace(r.PathValue("taskId"))
	if taskID == "" {
		h.writeErr(w, r, http.StatusNotFound, "growth.task_not_found")
		return
	}
	var in UpdateTaskDefRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	def, err := h.Store.UpdateTaskDef(r.Context(), api.UpdateTaskDefInput{
		TaskID:      taskID,
		Title:       in.Title,
		Description: in.Description,
		ActionKey:   in.ActionKey,
		TargetCount: in.TargetCount,
		ExpReward:   in.ExpReward,
		CoinReward:  in.CoinReward,
		Active:      in.Active,
		Now:         clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("growth.task.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("task", taskID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrInvalidInput) || errors.Is(err, api.ErrTaskNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; updated task already committed.
	h.Responder.OK(w, r, toTaskDefData(def))
}

func (h Handlers) adminDeleteTask(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	taskID := strings.TrimSpace(r.PathValue("taskId"))
	if taskID == "" {
		h.writeErr(w, r, http.StatusNotFound, "growth.task_not_found")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	err := h.Store.DeleteTaskDef(r.Context(), taskID)
	event := audit.Event{
		Action:  audit.Define("growth.task.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("task", taskID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, api.ErrTaskNotFound) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; deleted task already committed.
	h.Responder.NoContent(w, r)
}
