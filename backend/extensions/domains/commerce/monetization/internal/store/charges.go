package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/ledger"
)

const (
	maxChargeMessageRunes = 200
	defaultThankYouLimit  = 50
	maxThankYouLimit      = 100
)

// CreateCharge creates a single tip / charging order.
// In "wallet" payMode it atomically debits buyer balance, applies commission/splits,
// settles the order, and updates monthly + all-time thank-you boards in one transaction.
// In "callback" payMode it creates a pending order + checkout payment intent; thank-you boards
// update only once ProcessPaymentCallback confirms settlement.
func (s *MonetizationStore) CreateCharge(ctx context.Context, in api.CreateChargeInput, checkoutProvider billing.CheckoutProvider) (api.CreateChargeOutcome, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.CreateChargeOutcome{}, api.ErrFeatureDisabled
	}

	buyer := strings.TrimSpace(in.BuyerAccountID)
	recipient := strings.TrimSpace(in.RecipientAccountID)
	workKind := api.NormalizeWorkKind(in.WorkKind)
	workID := strings.TrimSpace(in.WorkID)
	msg := strings.TrimSpace(in.Message)
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	payMode := strings.ToLower(strings.TrimSpace(in.PayMode))
	if payMode == "" {
		payMode = api.PayModeWallet
	}

	if buyer == "" || recipient == "" {
		return api.CreateChargeOutcome{}, api.ErrInvalidInput
	}
	if buyer == recipient {
		return api.CreateChargeOutcome{}, api.ErrCannotTipSelf
	}
	if (workKind == "") != (workID == "") {
		return api.CreateChargeOutcome{}, api.ErrInvalidInput
	}
	if workKind != "" && !api.ValidWorkKind(workKind) {
		return api.CreateChargeOutcome{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(msg) > maxChargeMessageRunes {
		return api.CreateChargeOutcome{}, api.ErrInvalidInput
	}
	if idemKey == "" || utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.CreateChargeOutcome{}, api.ErrInvalidIdempotencyKey
	}
	if payMode != api.PayModeWallet && payMode != api.PayModeCallback {
		return api.CreateChargeOutcome{}, api.ErrInvalidInput
	}
	if in.AmountCents < cfg.MinChargeCents || in.AmountCents > cfg.MaxChargeCents {
		return api.CreateChargeOutcome{}, api.ErrChargeOutOfRange
	}
	cur, err := s.resolveCurrency(ctx, in.Currency)
	if err != nil {
		return api.CreateChargeOutcome{}, err
	}
	feeCents, netCents, err := billing.ComputeFee(in.AmountCents, cfg.PlatformCommissionBps)
	if err != nil {
		return api.CreateChargeOutcome{}, api.ErrInvalidInput
	}

	var out api.CreateChargeOutcome
	var notifyDoc *chargeDoc
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.CreateChargeOutcome{}
		notifyDoc = nil

		chargeCol, colErr := s.col(colCharges)
		if colErr != nil {
			return colErr
		}
		orderCol, colErr := s.col(colPaymentOrders)
		if colErr != nil {
			return colErr
		}
		thankYouCol, colErr := s.col(colThankYouAgg)
		if colErr != nil {
			return colErr
		}

		// Account-scoped idempotency check by (buyerAccountId, idempotencyKey).
		var existing chargeDoc
		findErr := chargeCol.FindOne(
			txCtx,
			datastore.And(datastore.Eq("buyerAccountId", buyer), datastore.Eq("idempotencyKey", idemKey)),
			datastore.FindOneOptions{},
			&existing,
		)
		if findErr == nil {
			if existing.BuyerAccountID != buyer || existing.RecipientAccountID != recipient || existing.AmountCents != in.AmountCents ||
				existing.Currency != cur || existing.PayMode != payMode || existing.WorkKind != workKind || existing.WorkID != workID ||
				existing.Anonymous != in.Anonymous || existing.Message != msg {
				return api.ErrIdempotencyConflict
			}
			balAfter, _ := s.getWalletBalanceTx(txCtx, buyer, cur)
			out = api.CreateChargeOutcome{
				Charge:            toCharge(existing),
				BuyerBalanceAfter: balAfter,
				Idempotent:        true,
			}
			return nil
		}
		if !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}

		now := s.nowMilli(in.Now)
		orderID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		monthKey := ledger.MonthKeyFromMillis(now)

		if payMode == api.PayModeWallet {
			settleRes, sErr := s.chargeBuyerTx(txCtx, chargeBuyerParams{
				orderID:            orderID,
				buyerAccountID:     buyer,
				recipientAccountID: recipient,
				workKind:           workKind,
				workID:             workID,
				category:           api.CategoryTipCharge,
				amountCents:        in.AmountCents,
				feeCents:           feeCents,
				netCents:           netCents,
				commissionBps:      cfg.PlatformCommissionBps,
				currency:           cur,
				idempotencyKey:     idemKey,
				now:                now,
			})
			if sErr != nil {
				return sErr
			}

			chDoc := chargeDoc{
				ID:                 orderID,
				OrderID:            orderID,
				BuyerAccountID:     buyer,
				BuyerUID:           in.BuyerUID,
				RecipientAccountID: recipient,
				RecipientUID:       in.RecipientUID,
				WorkKind:           workKind,
				WorkID:             workID,
				AmountCents:        in.AmountCents,
				PlatformFeeCents:   settleRes.PlatformFeeCents,
				NetCents:           settleRes.NetCents,
				Currency:           cur,
				PayMode:            payMode,
				Status:             api.OrderStatusSettled,
				Anonymous:          in.Anonymous,
				Message:            msg,
				TxID:               settleRes.TxID,
				SplitApplied:       settleRes.SplitApplied,
				IdempotencyKey:     idemKey,
				MonthKey:           monthKey,
				CreatedAt:          now,
				SettledAt:          now,
				UpdatedAt:          now,
			}
			if insErr := chargeCol.InsertOne(txCtx, chDoc); insErr != nil {
				return insErr
			}
			if err := incrementThankYouAggTx(txCtx, thankYouCol, chDoc, now); err != nil {
				return err
			}
			chCopy := chDoc
			notifyDoc = &chCopy
			out = api.CreateChargeOutcome{
				Charge:            toCharge(chDoc),
				BuyerBalanceAfter: settleRes.BuyerBalanceAfter,
				Idempotent:        false,
			}
			return nil
		}

		// payMode == "callback": persist pending order + pending charge, defer wallet/thank-you until callback verifies.
		orderDoc := paymentOrderDoc{
			ID:                 orderID,
			OrderID:            orderID,
			IdempotencyKey:     idemKey,
			BuyerAccountID:     buyer,
			RecipientAccountID: recipient,
			WorkKind:           workKind,
			WorkID:             workID,
			Category:           api.CategoryTipCharge,
			PayMode:            api.PayModeCallback,
			Status:             api.OrderStatusPending,
			GrossCents:         in.AmountCents,
			PlatformFeeCents:   feeCents,
			NetCents:           netCents,
			Currency:           cur,
			CommissionBps:      cfg.PlatformCommissionBps,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if insErr := orderCol.InsertOne(txCtx, orderDoc); insErr != nil {
			return insErr
		}

		chDoc := chargeDoc{
			ID:                 orderID,
			OrderID:            orderID,
			BuyerAccountID:     buyer,
			BuyerUID:           in.BuyerUID,
			RecipientAccountID: recipient,
			RecipientUID:       in.RecipientUID,
			WorkKind:           workKind,
			WorkID:             workID,
			AmountCents:        in.AmountCents,
			PlatformFeeCents:   feeCents,
			NetCents:           netCents,
			Currency:           cur,
			PayMode:            payMode,
			Status:             api.OrderStatusPending,
			Anonymous:          in.Anonymous,
			Message:            msg,
			IdempotencyKey:     idemKey,
			MonthKey:           monthKey,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if insErr := chargeCol.InsertOne(txCtx, chDoc); insErr != nil {
			return insErr
		}
		balAfter, _ := s.getWalletBalanceTx(txCtx, buyer, cur)
		out = api.CreateChargeOutcome{
			Charge:            toCharge(chDoc),
			BuyerBalanceAfter: balAfter,
			Idempotent:        false,
		}
		return nil
	})
	if err != nil {
		return api.CreateChargeOutcome{}, err
	}

	if payMode == api.PayModeCallback && checkoutProvider != nil && out.Charge.Status == api.OrderStatusPending {
		intent, intentErr := checkoutProvider.CreateIntent(ctx, billing.PaymentIntentRequest{
			OrderID:        out.Charge.OrderID,
			BuyerAccountID: buyer,
			Channel:        "callback",
			Amount:         billing.Money{AmountCents: out.Charge.AmountCents, Currency: out.Charge.Currency},
			Subject:        "creator_charge",
			IdempotencyKey: idemKey,
		})
		if intentErr != nil {
			return api.CreateChargeOutcome{}, intentErr
		}
		out.PaymentIntent = &intent
	}
	if notifyDoc != nil {
		s.notifyChargeSettled(ctx, *notifyDoc)
	}
	return out, nil
}

// GetCharge loads one tip / charging order by orderId.
func (s *MonetizationStore) GetCharge(ctx context.Context, orderID string) (api.Charge, bool, error) {
	id := strings.TrimSpace(orderID)
	if id == "" {
		return api.Charge{}, false, api.ErrInvalidInput
	}
	col, err := s.col(colCharges)
	if err != nil {
		return api.Charge{}, false, err
	}
	var doc chargeDoc
	err = col.FindOne(ctx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Charge{}, false, nil
	}
	if err != nil {
		return api.Charge{}, false, err
	}
	return toCharge(doc), true, nil
}

// GetThankYouBoard returns ranked supporters from monetization-thankyou-agg for a creator or work.
func (s *MonetizationStore) GetThankYouBoard(ctx context.Context, q api.ThankYouQuery) ([]api.ThankYouEntry, error) {
	scope := strings.ToLower(strings.TrimSpace(q.Scope))
	period := strings.ToLower(strings.TrimSpace(q.Period))
	if period == "" {
		period = api.ThankYouPeriodMonthly
	}
	var targetKey string
	switch scope {
	case api.ThankYouScopeCreator:
		targetKey = strings.TrimSpace(q.CreatorAccountID)
		if targetKey == "" {
			return nil, api.ErrInvalidInput
		}
	case api.ThankYouScopeWork:
		wk := api.NormalizeWorkKind(q.WorkKind)
		wid := strings.TrimSpace(q.WorkID)
		if wk == "" || wid == "" || !api.ValidWorkKind(wk) {
			return nil, api.ErrInvalidInput
		}
		targetKey = wk + ":" + wid
	default:
		return nil, api.ErrInvalidInput
	}

	var periodKey string
	switch period {
	case api.ThankYouPeriodMonthly:
		mk := strings.TrimSpace(q.MonthKey)
		if mk == "" {
			mk = ledger.MonthKeyFromMillis(s.nowMilli(0))
		}
		if !ledger.ValidMonthKey(mk) {
			return nil, api.ErrInvalidPeriodKey
		}
		periodKey = mk
	case api.ThankYouPeriodAllTime:
		periodKey = api.ThankYouAllKey
	default:
		return nil, api.ErrInvalidInput
	}

	limit := q.Limit
	if limit <= 0 {
		limit = defaultThankYouLimit
	}
	if limit > maxThankYouLimit {
		limit = maxThankYouLimit
	}

	col, err := s.col(colThankYouAgg)
	if err != nil {
		return nil, err
	}
	var docs []thankYouAggDoc
	if err := col.Find(
		ctx,
		datastore.And(
			datastore.Eq("scope", scope),
			datastore.Eq("targetKey", targetKey),
			datastore.Eq("periodKey", periodKey),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("totalCents"), datastore.Desc("lastChargedAt")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
		return nil, err
	}
	entries := make([]api.ThankYouEntry, 0, len(docs))
	for idx, d := range docs {
		entry := api.ThankYouEntry{
			Rank:             idx + 1,
			Scope:            d.Scope,
			CreatorAccountID: d.CreatorAccountID,
			WorkKind:         d.WorkKind,
			WorkID:           d.WorkID,
			PeriodKey:        d.PeriodKey,
			Anonymous:        d.Anonymous,
			TotalCents:       d.TotalCents,
			ChargeCount:      d.ChargeCount,
			LastMessage:      d.LastMessage,
			LastChargedAt:    d.LastChargedAt,
		}
		if !d.Anonymous {
			entry.SupporterAccountID = d.SupporterAccountID
			entry.SupporterUID = d.SupporterUID
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func incrementThankYouAggTx(txCtx context.Context, col datastore.Collection, ch chargeDoc, now int64) error {
	supporterKey := ch.BuyerAccountID
	supporterAcct := ch.BuyerAccountID
	supporterUID := ch.BuyerUID
	if ch.Anonymous {
		supporterKey = anonymousSupporterKey(ch.BuyerAccountID)
		supporterAcct = ""
		supporterUID = 0
	}
	monthKey := ch.MonthKey
	if monthKey == "" {
		monthKey = ledger.MonthKeyFromMillis(now)
	}

	type aggTarget struct {
		scope     string
		targetKey string
		creatorID string
		workKind  string
		workID    string
		periodKey string
	}
	targets := []aggTarget{
		{scope: api.ThankYouScopeCreator, targetKey: ch.RecipientAccountID, creatorID: ch.RecipientAccountID, periodKey: monthKey},
		{scope: api.ThankYouScopeCreator, targetKey: ch.RecipientAccountID, creatorID: ch.RecipientAccountID, periodKey: api.ThankYouAllKey},
	}
	if ch.WorkKind != "" && ch.WorkID != "" {
		workKey := ch.WorkKind + ":" + ch.WorkID
		targets = append(targets,
			aggTarget{scope: api.ThankYouScopeWork, targetKey: workKey, creatorID: ch.RecipientAccountID, workKind: ch.WorkKind, workID: ch.WorkID, periodKey: monthKey},
			aggTarget{scope: api.ThankYouScopeWork, targetKey: workKey, creatorID: ch.RecipientAccountID, workKind: ch.WorkKind, workID: ch.WorkID, periodKey: api.ThankYouAllKey},
		)
	}

	for _, t := range targets {
		docID := t.scope + "|" + t.targetKey + "|" + t.periodKey + "|" + supporterKey
		mut := datastore.NewMutation().
			SetOnInsert("scope", t.scope).
			SetOnInsert("targetKey", t.targetKey).
			SetOnInsert("creatorAccountId", t.creatorID).
			SetOnInsert("workKind", t.workKind).
			SetOnInsert("workId", t.workID).
			SetOnInsert("periodKey", t.periodKey).
			SetOnInsert("supporterKey", supporterKey).
			SetOnInsert("supporterAccountId", supporterAcct).
			SetOnInsert("supporterUid", supporterUID).
			SetOnInsert("anonymous", ch.Anonymous).
			Inc("totalCents", ch.AmountCents).
			Inc("chargeCount", int64(1)).
			Set("lastChargedAt", now).
			Set("updatedAt", now)
		if ch.Message != "" {
			mut = mut.Set("lastMessage", ch.Message)
		}
		if _, err := col.UpdateOne(txCtx, datastore.Eq("_id", docID), mut, true); err != nil {
			return err
		}
	}
	return nil
}

// decrementThankYouAggTx reverses a previously settled charge's contribution on creator
// and work thank-you leaderboards when a settled order is refunded.
func decrementThankYouAggTx(txCtx context.Context, col datastore.Collection, ch chargeDoc, now int64) error {
	supporterKey := ch.BuyerAccountID
	if ch.Anonymous {
		supporterKey = anonymousSupporterKey(ch.BuyerAccountID)
	}
	monthKey := ch.MonthKey
	if monthKey == "" {
		monthKey = ledger.MonthKeyFromMillis(now)
	}
	type aggTarget struct {
		scope     string
		targetKey string
		periodKey string
	}
	targets := []aggTarget{
		{scope: api.ThankYouScopeCreator, targetKey: ch.RecipientAccountID, periodKey: monthKey},
		{scope: api.ThankYouScopeCreator, targetKey: ch.RecipientAccountID, periodKey: api.ThankYouAllKey},
	}
	if ch.WorkKind != "" && ch.WorkID != "" {
		workKey := ch.WorkKind + ":" + ch.WorkID
		targets = append(targets,
			aggTarget{scope: api.ThankYouScopeWork, targetKey: workKey, periodKey: monthKey},
			aggTarget{scope: api.ThankYouScopeWork, targetKey: workKey, periodKey: api.ThankYouAllKey},
		)
	}
	for _, t := range targets {
		docID := t.scope + "|" + t.targetKey + "|" + t.periodKey + "|" + supporterKey
		var cur thankYouAggDoc
		err := col.FindOne(txCtx, datastore.Eq("_id", docID), datastore.FindOneOptions{}, &cur)
		if errors.Is(err, datastore.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		newTotal := max(int64(0), cur.TotalCents-ch.AmountCents)
		newCount := max(int64(0), cur.ChargeCount-1)
		if newTotal == 0 && newCount == 0 {
			if _, err := col.DeleteOne(txCtx, datastore.Eq("_id", docID)); err != nil {
				return err
			}
			continue
		}
		if _, err := col.UpdateOne(
			txCtx,
			datastore.Eq("_id", docID),
			datastore.NewMutation().Set("totalCents", newTotal).Set("chargeCount", newCount).Set("updatedAt", now),
			false,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *MonetizationStore) getWalletBalanceTx(txCtx context.Context, accountID, currency string) (int64, error) {
	col, err := s.col(colWallets)
	if err != nil {
		return 0, err
	}
	var doc walletDoc
	err = col.FindOne(txCtx, datastore.Eq("_id", walletKey(accountID, currency)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return doc.BalanceCents, nil
}

func (s *MonetizationStore) notifyChargeSettled(ctx context.Context, ch chargeDoc) {
	actorAcct := ch.BuyerAccountID
	actorUID := ch.BuyerUID
	if ch.Anonymous {
		actorAcct = ""
		actorUID = 0
	}
	s.notifyBestEffort(ctx, NoticeEvent{
		RecipientAccountID: ch.RecipientAccountID,
		Category:           "interaction",
		EventType:          "coin",
		ActorAccountID:     actorAcct,
		ActorUID:           actorUID,
		TargetKind:         ch.WorkKind,
		TargetID:           ch.WorkID,
		Title:              "New creator charge received",
		Summary:            fmt.Sprintf("%d %s", ch.AmountCents, ch.Currency),
		LinkPath:           "/creator/monetization",
		Priority:           "normal",
	})
}
