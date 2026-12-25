package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

func (h Handlers) toUserBadge(accountID string, cards map[string]ProfileCard) *UserBadgeData {
	id := strings.TrimSpace(accountID)
	if id == "" || strings.HasPrefix(id, "system:") {
		return nil
	}
	if card, ok := cards[id]; ok {
		return &UserBadgeData{
			AccountID: id,
			UID:       card.UID,
			Username:  card.Username,
			Nickname:  card.Nickname,
			Avatar:    card.Avatar,
		}
	}
	return nil
}

func (h Handlers) adminGetWallet(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	target, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	wallet, entries, total, err := h.Store.GetWalletAndLedger(r.Context(), api.WalletLedgerQuery{
		AccountID: target.AccountID,
		Currency:  r.URL.Query().Get("currency"),
		Category:  r.URL.Query().Get("category"),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	rows := make([]LedgerEntryData, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, toLedgerEntryData(e))
	}
	cards := h.hydrateProfileCards(r.Context(), []string{target.AccountID})
	user := h.toUserBadge(target.AccountID, cards)
	if user == nil {
		user = &UserBadgeData{AccountID: target.AccountID, UID: target.UID}
	} else if user.UID == 0 {
		user.UID = target.UID
	}
	h.Responder.OK(w, r, AdminWalletPageData{
		User: user,
		Wallet: WalletData{
			AccountID:                wallet.AccountID,
			Currency:                 wallet.Currency,
			BalanceCents:             wallet.BalanceCents,
			FrozenCents:              wallet.FrozenCents,
			EarningsAvailableCents:   wallet.EarningsAvailableCents,
			DisputedRefundCount:      wallet.DisputedRefundCount,
			DisputedEarningsCents:    wallet.DisputedEarningsCents,
			EarningsWithdrawalFrozen: wallet.EarningsWithdrawalFrozen,
			TotalCreditedCents:       wallet.TotalCreditedCents,
			TotalDebitedCents:        wallet.TotalDebitedCents,
			Version:                  wallet.Version,
			UpdatedAt:                wallet.UpdatedAt,
		},
		Entries: rows,
	}, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminDebitWallet(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	var in AdminDebitWalletRequest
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
	target, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	res, err := h.Store.AdminDebitWallet(r.Context(), api.AdminDebitInput{
		TargetAccountID:  target.AccountID,
		ReferenceOrderID: in.ReferenceOrderID,
		AmountCents:      in.AmountCents,
		Currency:         in.Currency,
		Reason:           in.Reason,
		IdempotencyKey:   in.IdempotencyKey,
		AdminAccountID:   p.AccountID,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditWalletAdminDebit,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.UID(uid),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditWalletAdminDebit,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, AdminDebitWalletData{
		TxID:             res.TxID,
		OrderID:          res.OrderID,
		ReferenceOrderID: res.ReferenceOrderID,
		AccountID:        res.AccountID,
		UID:              uid,
		Currency:         res.Currency,
		AmountCents:      res.AmountCents,
		BalanceAfter:     res.BalanceAfter,
		Idempotent:       res.Idempotent,
		CreatedAt:        res.CreatedAt,
	})
}

func (h Handlers) adminListLedger(w http.ResponseWriter, r *http.Request, _ access.Principal) {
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
	accountID := strings.TrimSpace(q.Get("accountId"))
	if rawUID := strings.TrimSpace(q.Get("uid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_uid")
			return
		}
		target, ok := h.resolveAccountByUID(w, r, uid)
		if !ok {
			return
		}
		accountID = target.AccountID
	}
	entries, total, err := h.Store.AdminListLedger(r.Context(), api.AdminLedgerQuery{
		AccountID: accountID,
		Currency:  strings.TrimSpace(q.Get("currency")),
		Category:  strings.TrimSpace(q.Get("category")),
		OrderID:   strings.TrimSpace(q.Get("orderId")),
		TxID:      strings.TrimSpace(q.Get("txId")),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	rows := make([]LedgerEntryData, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, toLedgerEntryData(e))
	}
	h.Responder.OK(w, r, rows, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminListOrders(w http.ResponseWriter, r *http.Request, _ access.Principal) {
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
	accountID := strings.TrimSpace(q.Get("accountId"))
	if rawUID := strings.TrimSpace(q.Get("uid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_uid")
			return
		}
		target, ok := h.resolveAccountByUID(w, r, uid)
		if !ok {
			return
		}
		accountID = target.AccountID
	}
	orders, total, err := h.Store.AdminListOrders(r.Context(), api.AdminOrderQuery{
		AccountID: accountID,
		Status:    strings.TrimSpace(q.Get("status")),
		Category:  strings.TrimSpace(q.Get("category")),
		PayMode:   strings.TrimSpace(q.Get("payMode")),
		OrderID:   strings.TrimSpace(q.Get("orderId")),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(orders)*2)
	for _, o := range orders {
		if !strings.HasPrefix(o.BuyerAccountID, "system:") && o.BuyerAccountID != "" {
			ids = append(ids, o.BuyerAccountID)
		}
		if !strings.HasPrefix(o.RecipientAccountID, "system:") && o.RecipientAccountID != "" {
			ids = append(ids, o.RecipientAccountID)
		}
	}
	cards := h.hydrateProfileCards(r.Context(), ids)
	rows := make([]AdminPaymentOrderData, 0, len(orders))
	for _, o := range orders {
		rows = append(rows, AdminPaymentOrderData{
			OrderID:            o.OrderID,
			TxID:               o.TxID,
			BuyerAccountID:     o.BuyerAccountID,
			Buyer:              h.toUserBadge(o.BuyerAccountID, cards),
			RecipientAccountID: o.RecipientAccountID,
			Recipient:          h.toUserBadge(o.RecipientAccountID, cards),
			WorkKind:           o.WorkKind,
			WorkID:             o.WorkID,
			Category:           o.Category,
			PayMode:            o.PayMode,
			Status:             o.Status,
			GrossCents:         o.GrossCents,
			PlatformFeeCents:   o.PlatformFeeCents,
			NetCents:           o.NetCents,
			Currency:           o.Currency,
			SplitApplied:       o.SplitApplied,
			Provider:           o.Provider,
			ProviderTxID:       o.ProviderTxID,
			DisputeReason:      o.DisputeReason,
			CreatedAt:          o.CreatedAt,
			SettledAt:          o.SettledAt,
			UpdatedAt:          o.UpdatedAt,
		})
	}
	h.Responder.OK(w, r, rows, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminListRunStatements(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	runID := strings.TrimSpace(r.PathValue("runId"))
	if runID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 50, 100, []string{"totalPayoutCents"}, "totalPayoutCents", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	stmts, total, err := h.Store.ListRunIncentiveStatements(r.Context(), runID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := h.toAdminIncentiveStatements(r, stmts)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) toAdminIncentiveStatements(r *http.Request, stmts []api.IncentiveStatement) []IncentiveStatementData {
	ids := make([]string, 0, len(stmts))
	for _, st := range stmts {
		if st.CreatorAccountID != "" && !strings.HasPrefix(st.CreatorAccountID, "system:") {
			ids = append(ids, st.CreatorAccountID)
		}
	}
	cards := h.hydrateProfileCards(r.Context(), ids)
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
			CreatorAccountID:   st.CreatorAccountID,
			Creator:            h.toUserBadge(st.CreatorAccountID, cards),
			Currency:           st.Currency,
			TotalPayoutCents:   st.TotalPayoutCents,
			TotalAdjustedScore: st.TotalAdjustedScore,
			WorkBreakdown:      lines,
			TxIDs:              st.TxIDs,
			SettledAt:          st.SettledAt,
		})
	}
	return out
}

func toLedgerEntryData(e api.LedgerEntry) LedgerEntryData {
	return LedgerEntryData{
		EntryID:       e.EntryID,
		TxID:          e.TxID,
		DebitAccount:  e.DebitAccount,
		CreditAccount: e.CreditAccount,
		AmountCents:   e.AmountCents,
		Currency:      e.Currency,
		Category:      e.Category,
		OrderID:       e.OrderID,
		WorkKind:      e.WorkKind,
		WorkID:        e.WorkID,
		CreatedAt:     e.CreatedAt,
	}
}
