package httpapi

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/checkout"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/ledger"
)

const maxCallbackBodyBytes = 1 << 20 // 1 MiB

func (h Handlers) getMyWallet(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	wallet, entries, total, err := h.Store.GetWalletAndLedger(r.Context(), api.WalletLedgerQuery{
		AccountID: p.AccountID,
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
		rows = append(rows, LedgerEntryData{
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
		})
	}
	h.Responder.OK(w, r, WalletPageData{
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

func (h Handlers) adminCreditWallet(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	var in AdminCreditWalletRequest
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
	res, err := h.Store.AdminCreditWallet(r.Context(), api.AdminCreditInput{
		TargetAccountID: target.AccountID,
		AmountCents:     in.AmountCents,
		Currency:        in.Currency,
		Reason:          in.Reason,
		IdempotencyKey:  in.IdempotencyKey,
		AdminAccountID:  p.AccountID,
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditWalletAdminCredit,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.UID(uid),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditWalletAdminCredit,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, AdminCreditWalletData{
		TxID:         res.TxID,
		OrderID:      res.OrderID,
		AccountID:    res.AccountID,
		UID:          uid,
		Currency:     res.Currency,
		AmountCents:  res.AmountCents,
		BalanceAfter: res.BalanceAfter,
		Idempotent:   res.Idempotent,
		CreatedAt:    res.CreatedAt,
	})
}

func (h Handlers) adminListRefundDisputes(w http.ResponseWriter, r *http.Request, _ access.Principal) {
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
	items, total, err := h.Store.ListRefundDisputes(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(items)*2)
	for _, it := range items {
		if it.BuyerAccountID != "" && !strings.HasPrefix(it.BuyerAccountID, "system:") {
			ids = append(ids, it.BuyerAccountID)
		}
		if it.RecipientAccountID != "" && !strings.HasPrefix(it.RecipientAccountID, "system:") {
			ids = append(ids, it.RecipientAccountID)
		}
	}
	cards := h.hydrateProfileCards(r.Context(), ids)
	rows := make([]RefundDisputeOrderData, 0, len(items))
	for _, it := range items {
		rows = append(rows, RefundDisputeOrderData{
			OrderID:            it.OrderID,
			TxID:               it.TxID,
			BuyerAccountID:     it.BuyerAccountID,
			Buyer:              h.toUserBadge(it.BuyerAccountID, cards),
			RecipientAccountID: it.RecipientAccountID,
			Recipient:          h.toUserBadge(it.RecipientAccountID, cards),
			Category:           it.Category,
			WorkKind:           it.WorkKind,
			WorkID:             it.WorkID,
			Status:             it.Status,
			GrossCents:         it.GrossCents,
			PlatformFeeCents:   it.PlatformFeeCents,
			NetCents:           it.NetCents,
			Currency:           it.Currency,
			SplitApplied:       it.SplitApplied,
			RefundEventID:      it.RefundEventID,
			RefundProvider:     it.RefundProvider,
			RefundProviderTxID: it.RefundProviderTxID,
			DisputeReason:      it.DisputeReason,
			SettledAt:          it.SettledAt,
			UpdatedAt:          it.UpdatedAt,
		})
	}
	h.Responder.OK(w, r, RefundDisputeListData{Items: rows}, &transport.Meta{Page: &transport.PageMeta{
		Page:     pg.Page,
		PageSize: pg.PageSize,
		Total:    total,
		HasMore:  int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminResolveRefundDispute(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	orderID := strings.TrimSpace(r.PathValue("orderId"))
	if orderID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	var in ResolveRefundDisputeRequest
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
	res, err := h.Store.ResolveRefundDispute(r.Context(), api.ResolveRefundDisputeInput{
		OrderID:        orderID,
		Action:         in.Action,
		Reason:         in.Reason,
		AdminAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditRefundDisputeResolve,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("payment_order", orderID),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditRefundDisputeResolve,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("payment_order", orderID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, PaymentCallbackData{
		OrderID:          res.OrderID,
		TxID:             res.TxID,
		EventID:          res.EventID,
		Status:           res.Status,
		GrossCents:       res.GrossCents,
		PlatformFeeCents: res.PlatformFeeCents,
		NetCents:         res.NetCents,
		Currency:         res.Currency,
		SplitApplied:     res.SplitApplied,
		Idempotent:       res.Idempotent,
		SettledAt:        res.SettledAt,
	})
}

func (h Handlers) paymentCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil || h.Checkout == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.callback_unavailable")
		return
	}
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxCallbackBodyBytes+1))
	if err != nil || len(rawBody) == 0 || len(rawBody) > maxCallbackBodyBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	sig := strings.TrimSpace(r.Header.Get(checkout.HeaderPaymentSignature))
	ts := strings.TrimSpace(r.Header.Get(checkout.HeaderPaymentTimestamp))
	headers := map[string]string{
		checkout.HeaderPaymentSignature: sig,
		checkout.HeaderPaymentTimestamp: ts,
	}
	ver, err := h.Checkout.VerifyCallback(r.Context(), billing.CallbackPayload{
		Provider:  strings.TrimSpace(r.URL.Query().Get("provider")),
		Headers:   headers,
		RawBody:   rawBody,
		Signature: sig,
		Timestamp: ts,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	outcome, err := h.Store.ProcessPaymentCallback(r.Context(), ver, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, PaymentCallbackData{
		OrderID:          outcome.OrderID,
		TxID:             outcome.TxID,
		EventID:          outcome.EventID,
		Status:           outcome.Status,
		GrossCents:       outcome.GrossCents,
		PlatformFeeCents: outcome.PlatformFeeCents,
		NetCents:         outcome.NetCents,
		Currency:         outcome.Currency,
		SplitApplied:     outcome.SplitApplied,
		Idempotent:       outcome.Idempotent,
		SettledAt:        outcome.SettledAt,
	})
}

func (h Handlers) createCharge(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateChargeRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.RecipientUID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_uid")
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
	recipient, ok := h.resolveAccountByUID(w, r, in.RecipientUID)
	if !ok {
		return
	}

	res, err := h.Store.CreateCharge(r.Context(), api.CreateChargeInput{
		BuyerAccountID:     p.AccountID,
		BuyerUID:           p.UID,
		RecipientAccountID: recipient.AccountID,
		RecipientUID:       recipient.UID,
		WorkKind:           in.WorkKind,
		WorkID:             in.WorkID,
		AmountCents:        in.AmountCents,
		Currency:           in.Currency,
		PayMode:            in.PayMode,
		Anonymous:          in.Anonymous,
		Message:            in.Message,
		IdempotencyKey:     in.IdempotencyKey,
		Now:                clock.Now(h.Clock).UnixMilli(),
	}, h.Checkout)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var intentDTO *PaymentIntentData
	if res.PaymentIntent != nil {
		intentDTO = &PaymentIntentData{
			Provider:      res.PaymentIntent.Provider,
			ProviderRef:   res.PaymentIntent.ProviderRef,
			OrderID:       res.PaymentIntent.OrderID,
			Status:        res.PaymentIntent.Status,
			CheckoutURL:   res.PaymentIntent.CheckoutURL,
			ClientPayload: res.PaymentIntent.ClientPayload,
			ExpiresAt:     res.PaymentIntent.ExpiresAt,
		}
	}
	data := CreateChargeData{
		Charge:            toChargeData(res.Charge, p.AccountID),
		BuyerBalanceAfter: res.BuyerBalanceAfter,
		Idempotent:        res.Idempotent,
		PaymentIntent:     intentDTO,
	}
	if res.Idempotent {
		h.Responder.OK(w, r, data)
		return
	}
	h.Responder.Created(w, r, data)
}

func (h Handlers) getCharge(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	orderID := strings.TrimSpace(r.PathValue("orderId"))
	if orderID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	ch, found, err := h.Store.GetCharge(r.Context(), orderID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "monetization.order_not_found")
		return
	}
	if ch.BuyerAccountID != p.AccountID && ch.RecipientAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "monetization.forbidden")
		return
	}
	h.Responder.OK(w, r, toChargeData(ch, p.AccountID))
}

func (h Handlers) getCreatorThankYouBoard(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "monetization.service_unavailable")
		return
	}
	creator, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	period, monthKey, limit, ok := h.parseThankYouParams(w, r)
	if !ok {
		return
	}
	entries, err := h.Store.GetThankYouBoard(r.Context(), api.ThankYouQuery{
		Scope:            api.ThankYouScopeCreator,
		CreatorAccountID: creator.AccountID,
		Period:           period,
		MonthKey:         monthKey,
		Limit:            limit,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	periodKey := monthKey
	if period == api.ThankYouPeriodAllTime {
		periodKey = api.ThankYouAllKey
	}
	h.Responder.OK(w, r, ThankYouBoardData{
		Scope:     api.ThankYouScopeCreator,
		Period:    period,
		PeriodKey: periodKey,
		TargetID:  strconv.FormatInt(uid, 10),
		Items:     h.toThankYouSupporterData(r, entries),
	})
}

func (h Handlers) getWorkThankYouBoard(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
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
	period, monthKey, limit, ok := h.parseThankYouParams(w, r)
	if !ok {
		return
	}
	entries, err := h.Store.GetThankYouBoard(r.Context(), api.ThankYouQuery{
		Scope:    api.ThankYouScopeWork,
		WorkKind: wk,
		WorkID:   wid,
		Period:   period,
		MonthKey: monthKey,
		Limit:    limit,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	periodKey := monthKey
	if period == api.ThankYouPeriodAllTime {
		periodKey = api.ThankYouAllKey
	}
	h.Responder.OK(w, r, ThankYouBoardData{
		Scope:     api.ThankYouScopeWork,
		Period:    period,
		PeriodKey: periodKey,
		TargetID:  wid,
		WorkKind:  wk,
		Items:     h.toThankYouSupporterData(r, entries),
	})
}

func (h Handlers) parseThankYouParams(w http.ResponseWriter, r *http.Request) (period, monthKey string, limit int, ok bool) {
	q := r.URL.Query()
	period = strings.ToLower(strings.TrimSpace(q.Get("period")))
	if period == "" {
		period = api.ThankYouPeriodMonthly
	}
	if period != api.ThankYouPeriodMonthly && period != api.ThankYouPeriodAllTime {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_input")
		return "", "", 0, false
	}
	monthKey = strings.TrimSpace(q.Get("month"))
	if period == api.ThankYouPeriodMonthly {
		if monthKey == "" {
			monthKey = ledger.MonthKeyFromMillis(clock.Now(h.Clock).UnixMilli())
		}
		if !ledger.ValidMonthKey(monthKey) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_period_key")
			return "", "", 0, false
		}
	}
	limit = 50
	if rawLim := strings.TrimSpace(q.Get("limit")); rawLim != "" {
		n, err := strconv.Atoi(rawLim)
		if err != nil || n < 1 || n > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "monetization.invalid_pagination")
			return "", "", 0, false
		}
		limit = n
	}
	return period, monthKey, limit, true
}

func (h Handlers) toThankYouSupporterData(r *http.Request, entries []api.ThankYouEntry) []ThankYouSupporterData {
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.Anonymous && e.SupporterAccountID != "" {
			ids = append(ids, e.SupporterAccountID)
		}
	}
	cards := h.hydrateProfileCards(r.Context(), ids)
	out := make([]ThankYouSupporterData, 0, len(entries))
	for _, e := range entries {
		row := ThankYouSupporterData{
			Rank:          e.Rank,
			Anonymous:     e.Anonymous,
			TotalCents:    e.TotalCents,
			ChargeCount:   e.ChargeCount,
			LastMessage:   e.LastMessage,
			LastChargedAt: e.LastChargedAt,
		}
		if !e.Anonymous {
			row.SupporterUID = e.SupporterUID
			if card, ok := cards[e.SupporterAccountID]; ok {
				row.Username = card.Username
				row.Nickname = card.Nickname
				row.Avatar = card.Avatar
				if row.SupporterUID == 0 {
					row.SupporterUID = card.UID
				}
			}
		}
		out = append(out, row)
	}
	return out
}

func toChargeData(c api.Charge, viewerAccountID string) ChargeData {
	out := ChargeData{
		OrderID:            c.OrderID,
		RecipientAccountID: c.RecipientAccountID,
		RecipientUID:       c.RecipientUID,
		WorkKind:           c.WorkKind,
		WorkID:             c.WorkID,
		AmountCents:        c.AmountCents,
		PlatformFeeCents:   c.PlatformFeeCents,
		NetCents:           c.NetCents,
		Currency:           c.Currency,
		PayMode:            c.PayMode,
		Status:             c.Status,
		Anonymous:          c.Anonymous,
		Message:            c.Message,
		TxID:               c.TxID,
		SplitApplied:       c.SplitApplied,
		MonthKey:           c.MonthKey,
		CreatedAt:          c.CreatedAt,
		SettledAt:          c.SettledAt,
	}
	// Expose buyer identity to the buyer themselves or when non-anonymous.
	if !c.Anonymous || viewerAccountID == c.BuyerAccountID {
		out.BuyerAccountID = c.BuyerAccountID
		out.BuyerUID = c.BuyerUID
	}
	return out
}
