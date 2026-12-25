package httpapi

import (
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/ledger"
)

func (h Handlers) adminIngestTelemetry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in IngestTelemetryRequest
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
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	if !ledger.ValidMonthKey(strings.TrimSpace(in.PeriodKey)) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_period_key")
		return
	}
	items := make([]api.WorkTelemetryItem, 0, len(in.Items))
	for _, row := range in.Items {
		creatorAcct := strings.TrimSpace(row.CreatorAccountID)
		if creatorAcct == "" && row.CreatorUID > 0 {
			acct, ok := h.resolveAccountByUID(w, r, row.CreatorUID)
			if !ok {
				return
			}
			creatorAcct = acct.AccountID
		}
		items = append(items, api.WorkTelemetryItem{
			PeriodKey:                  in.PeriodKey,
			WorkKind:                   row.WorkKind,
			WorkID:                     row.WorkID,
			CreatorAccountID:           creatorAcct,
			EffectiveCompletionSeconds: row.EffectiveCompletionSeconds,
			WeightedInteractions:       row.WeightedInteractions,
			WindowStart:                row.WindowStart,
			WindowEnd:                  row.WindowEnd,
		})
	}
	upserted, err := h.Store.UpsertWorkTelemetry(r.Context(), in.PeriodKey, in.Mode, items, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditIncentiveTelemetry,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("period", strings.TrimSpace(in.PeriodKey)),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditIncentiveTelemetry,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("period", strings.TrimSpace(in.PeriodKey)),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, IngestTelemetryData{
		PeriodKey: strings.TrimSpace(in.PeriodKey),
		Upserted:  upserted,
	})
}

func (h Handlers) adminTriggerIncentiveRun(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in TriggerIncentiveRunRequest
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
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	now := clock.Now(h.Clock).UnixMilli()
	periodKey := strings.TrimSpace(in.PeriodKey)
	if periodKey == "" {
		periodKey = ledger.PreviousMonthKey(now)
	}
	if !ledger.ValidMonthKey(periodKey) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_period_key")
		return
	}
	if in.DryRun {
		run, stmts, err := h.Store.PreviewIncentiveSettlement(r.Context(), periodKey, "admin-preview:"+p.AccountID, now)
		if err != nil {
			h.writeStoreErr(w, r, err)
			return
		}
		data := toIncentiveRunData(run)
		data.DryRun = true
		data.PreviewStatements = h.toAdminIncentiveStatements(r, stmts)
		h.Responder.OK(w, r, data)
		return
	}
	run, err := h.Store.RunIncentiveSettlement(r.Context(), periodKey, "admin:"+p.AccountID, now)
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditIncentiveRun,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("period", periodKey),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditIncentiveRun,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("period", periodKey),
		Outcome: audit.Succeeded,
	})
	data := toIncentiveRunData(run)
	if run.Idempotent {
		h.Responder.OK(w, r, data)
		return
	}
	h.Responder.Created(w, r, data)
}

func (h Handlers) adminListIncentiveRuns(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"startedAt"}, "startedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	runs, total, err := h.Store.ListIncentiveRuns(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]IncentiveRunData, 0, len(runs))
	for _, run := range runs {
		out = append(out, toIncentiveRunData(run))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listCreatorIncentiveStatements(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"periodKey"}, "periodKey", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	stmts, total, err := h.Store.ListCreatorIncentiveStatements(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]IncentiveStatementData, 0, len(stmts))
	for _, st := range stmts {
		lines := make([]IncentiveWorkLineData, 0, len(st.WorkBreakdown))
		for _, l := range st.WorkBreakdown {
			lines = append(lines, IncentiveWorkLineData{
				WorkKind:          l.WorkKind,
				WorkID:            l.WorkID,
				RawScore:          l.RawScore,
				FraudFactor:       l.FraudFactor,
				AdjustedScore:     l.AdjustedScore,
				GrossWorkCents:    l.GrossWorkCents,
				CreatorShareCents: l.CreatorShareCents,
				SplitApplied:      l.SplitApplied,
				Role:              l.Role,
			})
		}
		out = append(out, IncentiveStatementData{
			StatementID:        st.StatementID,
			RunID:              st.RunID,
			PeriodKey:          st.PeriodKey,
			Currency:           st.Currency,
			TotalPayoutCents:   st.TotalPayoutCents,
			TotalAdjustedScore: st.TotalAdjustedScore,
			WorkBreakdown:      lines,
			TxIDs:              st.TxIDs,
			SettledAt:          st.SettledAt,
		})
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) proposeSplitAgreement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	wk := api.NormalizeWorkKind(r.PathValue("workKind"))
	wid := strings.TrimSpace(r.PathValue("workId"))
	if !api.ValidWorkKind(wk) || wid == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	var in ProposeSplitAgreementRequest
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
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}

	rules := make([]api.SplitRuleWithAcceptance, 0, len(in.Rules))
	for _, rIn := range in.Rules {
		acctID := strings.TrimSpace(rIn.AccountID)
		uid := rIn.UID
		if acctID == "" && uid > 0 {
			acct, ok := h.resolveAccountByUID(w, r, uid)
			if !ok {
				return
			}
			acctID = acct.AccountID
			uid = acct.UID
		} else if acctID != "" && uid == 0 && h.Accounts != nil {
			if acct, found, err := h.Accounts.ByAccountID(r.Context(), acctID); err == nil && found {
				uid = acct.UID
			}
		}
		rules = append(rules, api.SplitRuleWithAcceptance{
			AccountID: acctID,
			UID:       uid,
			Role:      strings.TrimSpace(rIn.Role),
			ShareBps:  rIn.ShareBps,
		})
	}

	agree, err := h.Store.ProposeSplitAgreement(r.Context(), api.ProposeSplitInput{
		WorkKind:          wk,
		WorkID:            wid,
		ProposerAccountID: p.AccountID,
		Rules:             rules,
		Now:               clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toSplitAgreementData(agree))
}

func (h Handlers) getWorkSplitAgreement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	wk := api.NormalizeWorkKind(r.PathValue("workKind"))
	wid := strings.TrimSpace(r.PathValue("workId"))
	if !api.ValidWorkKind(wk) || wid == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	view, err := h.Store.GetWorkSplitAgreement(r.Context(), wk, wid)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !isSplitViewParticipant(view, p.AccountID) {
		h.writeErr(w, r, http.StatusForbidden, "monetization.forbidden")
		return
	}
	out := WorkSplitAgreementData{
		WorkKind: view.WorkKind,
		WorkID:   view.WorkID,
	}
	if view.Active != nil {
		d := toSplitAgreementData(*view.Active)
		out.Active = &d
	}
	if view.Pending != nil {
		d := toSplitAgreementData(*view.Pending)
		out.Pending = &d
	}
	if view.Latest != nil {
		d := toSplitAgreementData(*view.Latest)
		out.Latest = &d
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) respondSplitAgreement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	aid := strings.TrimSpace(r.PathValue("agreementId"))
	if aid == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	var in RespondSplitAgreementRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action != "accept" && action != "reject" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	agree, err := h.Store.RespondSplitAgreement(r.Context(), aid, p.AccountID, action == "accept", clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toSplitAgreementData(agree))
}

func (h Handlers) listMySplitAgreements(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"updatedAt"}, "updatedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	items, total, err := h.Store.ListAccountSplitAgreements(r.Context(), p.AccountID, r.URL.Query().Get("status"), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]SplitAgreementData, 0, len(items))
	for _, ag := range items {
		out = append(out, toSplitAgreementData(ag))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listCreatorSplitLedger(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	q := r.URL.Query()
	items, total, err := h.Store.ListCreatorSplitLedger(r.Context(), api.SplitLedgerQuery{
		RecipientAccountID: p.AccountID,
		WorkKind:           q.Get("workKind"),
		WorkID:             q.Get("workId"),
		Category:           q.Get("category"),
		Page:               pg.Page,
		PageSize:           pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]SplitLedgerEntryData, 0, len(items))
	for _, sl := range items {
		out = append(out, SplitLedgerEntryData{
			SplitEntryID:  sl.SplitEntryID,
			TxID:          sl.TxID,
			OrderID:       sl.OrderID,
			AgreementID:   sl.AgreementID,
			WorkKind:      sl.WorkKind,
			WorkID:        sl.WorkID,
			Category:      sl.Category,
			Role:          sl.Role,
			ShareBps:      sl.ShareBps,
			GrossNetCents: sl.GrossNetCents,
			AmountCents:   sl.AmountCents,
			Currency:      sl.Currency,
			CreatedAt:     sl.CreatedAt,
		})
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func toIncentiveRunData(r api.IncentiveRun) IncentiveRunData {
	return IncentiveRunData{
		RunID:               r.RunID,
		PeriodKey:           r.PeriodKey,
		PoolBudgetCents:     r.PoolBudgetCents,
		Currency:            r.Currency,
		DistributedCents:    r.DistributedCents,
		TotalQualityScore:   r.TotalQualityScore,
		EligibleWorkCount:   r.EligibleWorkCount,
		ExcludedWorkCount:   r.ExcludedWorkCount,
		SettledCreatorCount: r.SettledCreatorCount,
		Status:              r.Status,
		TriggeredBy:         r.TriggeredBy,
		Idempotent:          r.Idempotent,
		StartedAt:           r.StartedAt,
		CompletedAt:         r.CompletedAt,
	}
}

func toSplitAgreementData(ag api.SplitAgreement) SplitAgreementData {
	rules := make([]SplitRuleData, 0, len(ag.Rules))
	for _, r := range ag.Rules {
		rules = append(rules, SplitRuleData{
			AccountID:  r.AccountID,
			UID:        r.UID,
			Role:       r.Role,
			ShareBps:   r.ShareBps,
			Accepted:   r.Accepted,
			AcceptedAt: r.AcceptedAt,
		})
	}
	return SplitAgreementData{
		AgreementID:       ag.AgreementID,
		WorkKind:          ag.WorkKind,
		WorkID:            ag.WorkID,
		ProposerAccountID: ag.ProposerAccountID,
		Status:            ag.Status,
		Rules:             rules,
		CreatedAt:         ag.CreatedAt,
		UpdatedAt:         ag.UpdatedAt,
		ActivatedAt:       ag.ActivatedAt,
	}
}

func isSplitViewParticipant(view api.WorkSplitView, accountID string) bool {
	check := func(ag *api.SplitAgreement) bool {
		if ag == nil {
			return false
		}
		if ag.ProposerAccountID == accountID {
			return true
		}
		for _, r := range ag.Rules {
			if r.AccountID == accountID {
				return true
			}
		}
		return false
	}
	return check(view.Active) || check(view.Pending) || check(view.Latest)
}
