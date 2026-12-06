package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

func (h Handlers) listMyCoinLedger(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	bal, entries, total, err := h.Store.ListCoinLedger(r.Context(), api.CoinLedgerQuery{
		AccountID: p.AccountID,
		Reason:    r.URL.Query().Get("reason"),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]CoinJournalEntryData, 0, len(entries))
	for _, e := range entries {
		items = append(items, CoinJournalEntryData{
			EntryID:        e.EntryID,
			TxID:           e.TxID,
			DebitAccount:   e.DebitAccount,
			CreditAccount:  e.CreditAccount,
			Direction:      e.Direction,
			Amount:         e.Amount,
			Reason:         e.Reason,
			RefKind:        e.RefKind,
			RefID:          e.RefID,
			BalanceAfter:   e.BalanceAfter,
			IdempotencyKey: e.IdempotencyKey,
			CreatedAt:      e.CreatedAt,
		})
	}
	h.Responder.OK(w, r, CoinLedgerPageData{
		Wallet: CoinBalanceData{
			AccountID:     bal.AccountID,
			Balance:       bal.Balance,
			TotalCredited: bal.TotalCredited,
			TotalDebited:  bal.TotalDebited,
			Version:       bal.Version,
			UpdatedAt:     bal.UpdatedAt,
		},
		Entries: items,
	}, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) spendCoins(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in SpendCoinsRequest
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
	res, err := h.Store.SpendCoins(r.Context(), api.SpendCoinsInput{
		AccountID:      p.AccountID,
		UID:            p.UID,
		Reason:         in.Reason,
		Amount:         in.Amount,
		RefKind:        in.RefKind,
		RefID:          in.RefID,
		IdempotencyKey: in.IdempotencyKey,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, SpendCoinsData{
		EntryID:          res.EntryID,
		TxID:             res.TxID,
		Amount:           res.Amount,
		Reason:           res.Reason,
		BalanceAfter:     res.BalanceAfter,
		Idempotent:       res.Idempotent,
		RetroactiveCards: res.RetroactiveCards,
	})
}

func (h Handlers) createMyFanclub(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateFanclubRequest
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
	club, err := h.Store.CreateFanclub(r.Context(), api.CreateFanclubInput{
		CreatorAccountID: p.AccountID,
		CreatorUID:       p.UID,
		MedalName:        in.MedalName,
		Description:      in.Description,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toFanclubData(club))
}

func (h Handlers) updateMyFanclub(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in UpdateFanclubRequest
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
	club, err := h.Store.UpdateFanclub(r.Context(), api.UpdateFanclubInput{
		CreatorAccountID: p.AccountID,
		MedalName:        in.MedalName,
		Description:      in.Description,
		Active:           in.Active,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toFanclubData(club))
}

func (h Handlers) getUserFanclub(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
		w.Header().Set("Cache-Control", "no-store")
	}
	club, membership, err := h.Store.GetFanclubByCreator(r.Context(), creator.AccountID, viewerID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var memData *FanclubMemberData
	if membership != nil {
		m := toFanclubMemberData(*membership)
		memData = &m
	}
	h.Responder.OK(w, r, PublicFanclubData{
		Fanclub:          toFanclubData(club),
		ViewerMembership: memData,
	})
}

func (h Handlers) joinFanclub(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	creatorUID, ok := h.parseUID(w, r, "creatorUid")
	if !ok {
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, creatorUID)
	if !ok {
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
	mem, joined, err := h.Store.JoinFanclub(r.Context(), creator.AccountID, p.AccountID, p.UID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, JoinFanclubData{
		Joined:     joined,
		Membership: toFanclubMemberData(mem),
	})
}

func (h Handlers) leaveFanclub(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	creatorUID, ok := h.parseUID(w, r, "creatorUid")
	if !ok {
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, creatorUID)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	if err := h.Store.LeaveFanclub(r.Context(), creator.AccountID, p.AccountID, clock.Now(h.Clock).UnixMilli()); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) recordIntimacy(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	creatorUID, ok := h.parseUID(w, r, "creatorUid")
	if !ok {
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, creatorUID)
	if !ok {
		return
	}
	var in RecordIntimacyRequest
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
	res, err := h.Store.RecordIntimacy(r.Context(), api.RecordIntimacyInput{
		CreatorAccountID: creator.AccountID,
		MemberAccountID:  p.AccountID,
		Amount:           in.Amount,
		Source:           in.Source,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, RecordIntimacyData{
		CreatorAccountID: res.CreatorAccountID,
		CreatorUID:       res.CreatorUID,
		MedalName:        res.MedalName,
		Intimacy:         res.Intimacy,
		Added:            res.Added,
		Decayed:          res.Decayed,
		DailyIntimacy:    res.DailyIntimacy,
		DailyCap:         res.DailyCap,
		DailyRemaining:   res.DailyRemaining,
		Capped:           res.Capped,
		Level:            res.Level,
		PreviousLevel:    res.PreviousLevel,
		LeveledUp:        res.LeveledUp,
	})
}

func (h Handlers) listMyFanclubs(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	rows, err := h.Store.ListMyFanclubs(r.Context(), p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]FanclubMemberData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toFanclubMemberData(row))
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) equipFanMedal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	creatorUID, ok := h.parseUID(w, r, "creatorUid")
	if !ok {
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, creatorUID)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	mem, err := h.Store.EquipFanMedal(r.Context(), p.AccountID, creator.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toFanclubMemberData(mem))
}

func (h Handlers) getMyAnnualReport(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	year, ok := h.parseYear(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	report, err := h.Store.GetOrGenerateAnnualReport(r.Context(), p.AccountID, p.UID, year, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toAnnualReportData(report))
}

func (h Handlers) adminGenerateAnnualReport(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	year, ok := h.parseYear(w, r)
	if !ok {
		return
	}
	var in GenerateAnnualReportRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Draining empty generate request body keeps HTTP/1.1 connection reusable.
	}
	if h.Jobs == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	acctID := strings.TrimSpace(in.AccountID)
	targetUID := in.UID
	if acctID == "" && targetUID > 0 {
		acct, okAcct := h.resolveAccountByUID(w, r, targetUID)
		if !okAcct {
			return
		}
		acctID = acct.AccountID
		targetUID = acct.UID
	}

	payloadBytes, err := json.Marshal(map[string]any{
		"year":      year,
		"accountId": acctID,
		"uid":       targetUID,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	dedupe := fmt.Sprintf("growth-annual-%d-all", year)
	if acctID != "" {
		dedupe = fmt.Sprintf("growth-annual-%d-%s", year, acctID)
	}
	jobID, err := h.Jobs.Enqueue(r.Context(), jobs.Request{
		Queue:       jobs.QueueHeavy,
		Kind:        api.JobKindGenerateAnnualReport,
		DedupeKey:   dedupe,
		Payload:     payloadBytes,
		RunAt:       clock.Now(h.Clock),
		MaxAttempts: 3,
	})
	event := audit.Event{
		Action:  audit.Define("growth.annual_report.generate"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("annual_report", fmt.Sprintf("%d", year)),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		if errors.Is(err, jobs.ErrDuplicateJob) {
			event.Outcome = audit.Unchanged
			_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; duplicate job is already queued.
			h.Responder.OK(w, r, EnqueueAnnualReportData{
				JobID:  dedupe,
				Year:   year,
				Queue:  jobs.QueueHeavy,
				Status: "already_queued",
			})
			return
		}
		event.Outcome = audit.Failed
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; HTTP error still proceeds.
		h.writeErr(w, r, http.StatusServiceUnavailable, "growth.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; batch job already enqueued.
	h.Responder.OK(w, r, EnqueueAnnualReportData{
		JobID:  jobID,
		Year:   year,
		Queue:  jobs.QueueHeavy,
		Status: "queued",
	})
}
