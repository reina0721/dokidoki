package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/config"
)

func loadSettledPayoutLegsTx(txCtx context.Context, splitLedgerCol datastore.Collection, order paymentOrderDoc) ([]resolvedLeg, error) {
	if order.NetCents <= 0 {
		return nil, nil
	}
	if order.SplitApplied {
		var rows []splitLedgerDoc
		if err := splitLedgerCol.Find(txCtx, datastore.Eq("orderId", order.OrderID), datastore.FindOptions{}, &rows); err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			legs := make([]resolvedLeg, 0, len(rows))
			for _, r := range rows {
				if r.AmountCents > 0 {
					legs = append(legs, resolvedLeg{
						recipientAccountID: r.RecipientAccountID,
						role:               r.Role,
						shareBps:           r.ShareBps,
						amountCents:        r.AmountCents,
					})
				}
			}
			slices.SortFunc(legs, func(a, b resolvedLeg) int {
				return strings.Compare(a.recipientAccountID, b.recipientAccountID)
			})
			return legs, nil
		}
	}
	recipient := order.RecipientAccountID
	if recipient == "" {
		recipient = api.SystemAccountPlatformRevenue
	}
	return []resolvedLeg{{
		recipientAccountID: recipient,
		role:               "primary",
		amountCents:        order.NetCents,
	}}, nil
}

func (s *MonetizationStore) handleSettledOrderRefundTx(
	txCtx context.Context,
	orderCol, walletCol, ledgerCol, splitLedgerCol, chargeCol, thankYouCol datastore.Collection,
	order paymentOrderDoc,
	eventID, provider, providerTxID, policy string,
	ts int64,
) (api.CallbackOutcome, error) {
	legs, err := loadSettledPayoutLegsTx(txCtx, splitLedgerCol, order)
	if err != nil {
		return api.CallbackOutcome{}, err
	}
	insufficient := false
	if policy == config.RefundPolicyManualReview {
		for _, leg := range legs {
			if leg.amountCents <= 0 || isSystemAccount(leg.recipientAccountID) {
				continue
			}
			var w walletDoc
			err := walletCol.FindOne(txCtx, datastore.Eq("_id", walletKey(leg.recipientAccountID, order.Currency)), datastore.FindOneOptions{}, &w)
			if errors.Is(err, datastore.ErrNotFound) {
				insufficient = true
				break
			}
			if err != nil {
				return api.CallbackOutcome{}, err
			}
			if w.EarningsAvailableCents < leg.amountCents {
				insufficient = true
				break
			}
		}
	}
	if insufficient {
		return s.openRefundDisputeTx(txCtx, orderCol, walletCol, chargeCol, order, legs, eventID, provider, providerTxID, ts)
	}
	return s.executeSettledRefundReversalTx(txCtx, orderCol, walletCol, ledgerCol, chargeCol, thankYouCol, order, legs, eventID, provider, providerTxID, api.OrderStatusSettled, false, ts)
}

func (s *MonetizationStore) openRefundDisputeTx(
	txCtx context.Context,
	orderCol, walletCol, chargeCol datastore.Collection,
	order paymentOrderDoc,
	legs []resolvedLeg,
	eventID, provider, providerTxID string,
	ts int64,
) (api.CallbackOutcome, error) {
	res, err := orderCol.UpdateOne(
		txCtx,
		datastore.And(datastore.Eq("_id", order.OrderID), datastore.Eq("status", api.OrderStatusSettled)),
		datastore.NewMutation().
			Set("status", api.OrderStatusRefundDisputed).
			Set("refundEventId", eventID).
			Set("refundProvider", provider).
			Set("refundProviderTxId", providerTxID).
			Set("disputeReason", "insufficient_creator_earnings").
			Set("updatedAt", ts),
		false,
	)
	if err != nil {
		return api.CallbackOutcome{}, err
	}
	if res.Matched != 1 {
		return api.CallbackOutcome{}, api.ErrInvalidOrderState
	}
	for _, leg := range legs {
		if leg.amountCents <= 0 || isSystemAccount(leg.recipientAccountID) {
			continue
		}
		if _, err := walletCol.UpdateOne(
			txCtx,
			datastore.Eq("_id", walletKey(leg.recipientAccountID, order.Currency)),
			datastore.NewMutation().
				SetOnInsert("accountId", leg.recipientAccountID).
				SetOnInsert("currency", order.Currency).
				SetOnInsert("balanceCents", int64(0)).
				SetOnInsert("frozenCents", int64(0)).
				SetOnInsert("earningsAvailableCents", int64(0)).
				SetOnInsert("totalCreditedCents", int64(0)).
				SetOnInsert("totalDebitedCents", int64(0)).
				SetOnInsert("createdAt", ts).
				Inc("disputedRefundCount", int64(1)).
				Inc("disputedEarningsCents", leg.amountCents).
				Inc("version", int64(1)).
				Set("updatedAt", ts),
			true,
		); err != nil {
			return api.CallbackOutcome{}, err
		}
	}
	if _, err := chargeCol.UpdateOne(
		txCtx,
		datastore.Eq("_id", order.OrderID),
		datastore.NewMutation().Set("status", api.OrderStatusRefundDisputed).Set("updatedAt", ts),
		false,
	); err != nil {
		return api.CallbackOutcome{}, err
	}
	return api.CallbackOutcome{
		OrderID:          order.OrderID,
		TxID:             order.TxID,
		EventID:          eventID,
		Status:           api.OrderStatusRefundDisputed,
		GrossCents:       order.GrossCents,
		PlatformFeeCents: order.PlatformFeeCents,
		NetCents:         order.NetCents,
		Currency:         order.Currency,
		SplitApplied:     order.SplitApplied,
		Idempotent:       false,
		SettledAt:        order.SettledAt,
	}, nil
}

func (s *MonetizationStore) executeSettledRefundReversalTx(
	txCtx context.Context,
	orderCol, walletCol, ledgerCol, chargeCol, thankYouCol datastore.Collection,
	order paymentOrderDoc,
	legs []resolvedLeg,
	eventID, provider, providerTxID, expectedStatus string,
	clearDispute bool,
	ts int64,
) (api.CallbackOutcome, error) {
	refundTxID, err := newID(ts)
	if err != nil {
		return api.CallbackOutcome{}, err
	}
	if order.PlatformFeeCents > 0 {
		if err := appendLedgerTx(txCtx, ledgerCol, refundTxID, api.SystemAccountPlatformFee, api.SystemAccountGateway, order.PlatformFeeCents, order.Currency, api.CategoryRefundReversal, order.OrderID, order.WorkKind, order.WorkID, ts); err != nil {
			return api.CallbackOutcome{}, err
		}
	}
	for _, leg := range legs {
		if leg.amountCents <= 0 {
			continue
		}
		if !isSystemAccount(leg.recipientAccountID) {
			mut := datastore.NewMutation().
				SetOnInsert("accountId", leg.recipientAccountID).
				SetOnInsert("currency", order.Currency).
				SetOnInsert("balanceCents", int64(0)).
				SetOnInsert("frozenCents", int64(0)).
				SetOnInsert("totalCreditedCents", int64(0)).
				SetOnInsert("createdAt", ts).
				Inc("earningsAvailableCents", -leg.amountCents).
				Inc("totalDebitedCents", leg.amountCents).
				Inc("version", int64(1)).
				Set("updatedAt", ts)
			if clearDispute {
				mut = mut.Inc("disputedRefundCount", int64(-1)).Inc("disputedEarningsCents", -leg.amountCents)
			}
			if _, err := walletCol.UpdateOne(txCtx, datastore.Eq("_id", walletKey(leg.recipientAccountID, order.Currency)), mut, true); err != nil {
				return api.CallbackOutcome{}, err
			}
		}
		if err := appendLedgerTx(txCtx, ledgerCol, refundTxID, leg.recipientAccountID, api.SystemAccountGateway, leg.amountCents, order.Currency, api.CategoryRefundReversal, order.OrderID, order.WorkKind, order.WorkID, ts); err != nil {
			return api.CallbackOutcome{}, err
		}
	}

	mut := datastore.NewMutation().
		Set("status", api.OrderStatusRefunded).
		Set("refundTxId", refundTxID).
		Set("refundedAt", ts).
		Set("updatedAt", ts)
	if eventID != "" {
		mut = mut.Set("refundEventId", eventID)
	}
	if provider != "" {
		mut = mut.Set("refundProvider", provider)
	}
	if providerTxID != "" {
		mut = mut.Set("refundProviderTxId", providerTxID)
	}
	if clearDispute {
		mut = mut.Unset("disputeReason")
	}
	res, err := orderCol.UpdateOne(
		txCtx,
		datastore.And(datastore.Eq("_id", order.OrderID), datastore.Eq("status", expectedStatus)),
		mut,
		false,
	)
	if err != nil {
		return api.CallbackOutcome{}, err
	}
	if res.Matched != 1 {
		return api.CallbackOutcome{}, api.ErrInvalidOrderState
	}

	var ch chargeDoc
	chErr := chargeCol.FindOneAndUpdate(
		txCtx,
		datastore.Eq("_id", order.OrderID),
		datastore.NewMutation().Set("status", api.OrderStatusRefunded).Set("updatedAt", ts),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&ch,
	)
	if chErr == nil {
		if err := decrementThankYouAggTx(txCtx, thankYouCol, ch, ts); err != nil {
			return api.CallbackOutcome{}, err
		}
	} else if !errors.Is(chErr, datastore.ErrNotFound) {
		return api.CallbackOutcome{}, chErr
	}

	evOut := eventID
	if evOut == "" {
		evOut = order.RefundEventID
	}
	return api.CallbackOutcome{
		OrderID:          order.OrderID,
		TxID:             refundTxID,
		EventID:          evOut,
		Status:           api.OrderStatusRefunded,
		GrossCents:       order.GrossCents,
		PlatformFeeCents: order.PlatformFeeCents,
		NetCents:         order.NetCents,
		Currency:         order.Currency,
		SplitApplied:     order.SplitApplied,
		Idempotent:       false,
		SettledAt:        order.SettledAt,
	}, nil
}

// ListRefundDisputes returns paginated settled orders held in refund_disputed status.
func (s *MonetizationStore) ListRefundDisputes(ctx context.Context, page, pageSize int) ([]api.RefundDisputeOrder, int64, error) {
	page, pageSize = normalizePagination(page, pageSize)
	orderCol, err := s.col(colPaymentOrders)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("status", api.OrderStatusRefundDisputed)
	total, err := orderCol.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []paymentOrderDoc
	if err := orderCol.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("orderId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.RefundDisputeOrder, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.RefundDisputeOrder{
			OrderID:            d.OrderID,
			TxID:               d.TxID,
			BuyerAccountID:     d.BuyerAccountID,
			RecipientAccountID: d.RecipientAccountID,
			Category:           d.Category,
			WorkKind:           d.WorkKind,
			WorkID:             d.WorkID,
			Status:             d.Status,
			GrossCents:         d.GrossCents,
			PlatformFeeCents:   d.PlatformFeeCents,
			NetCents:           d.NetCents,
			Currency:           d.Currency,
			SplitApplied:       d.SplitApplied,
			RefundEventID:      d.RefundEventID,
			RefundProvider:     d.RefundProvider,
			RefundProviderTxID: d.RefundProviderTxID,
			DisputeReason:      d.DisputeReason,
			SettledAt:          d.SettledAt,
			UpdatedAt:          d.UpdatedAt,
		})
	}
	return out, total, nil
}

// ResolveRefundDispute resolves a manual_review refund dispute by either completing the
// atomic ledger reversal (allowing negative creator earnings if still insufficient) or
// dismissing the dispute and unfreezing affected creator wallets.
func (s *MonetizationStore) ResolveRefundDispute(ctx context.Context, in api.ResolveRefundDisputeInput) (api.CallbackOutcome, error) {
	orderID := strings.TrimSpace(in.OrderID)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if orderID == "" || (action != api.RefundDisputeActionComplete && action != api.RefundDisputeActionDismiss) {
		return api.CallbackOutcome{}, api.ErrInvalidInput
	}
	var out api.CallbackOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.CallbackOutcome{}
		orderCol, colErr := s.col(colPaymentOrders)
		if colErr != nil {
			return colErr
		}
		walletCol, colErr := s.col(colWallets)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.col(colLedgerEntries)
		if colErr != nil {
			return colErr
		}
		splitLedgerCol, colErr := s.col(colSplitLedger)
		if colErr != nil {
			return colErr
		}
		chargeCol, colErr := s.col(colCharges)
		if colErr != nil {
			return colErr
		}
		thankYouCol, colErr := s.col(colThankYouAgg)
		if colErr != nil {
			return colErr
		}

		var order paymentOrderDoc
		ordErr := orderCol.FindOne(txCtx, datastore.Eq("_id", orderID), datastore.FindOneOptions{}, &order)
		if errors.Is(ordErr, datastore.ErrNotFound) {
			return api.ErrOrderNotFound
		}
		if ordErr != nil {
			return ordErr
		}
		if order.Status != api.OrderStatusRefundDisputed {
			return api.ErrInvalidOrderState
		}
		legs, legErr := loadSettledPayoutLegsTx(txCtx, splitLedgerCol, order)
		if legErr != nil {
			return legErr
		}
		ts := s.nowMilli(in.Now)
		if action == api.RefundDisputeActionComplete {
			resOut, rErr := s.executeSettledRefundReversalTx(
				txCtx, orderCol, walletCol, ledgerCol, chargeCol, thankYouCol,
				order, legs, order.RefundEventID, order.RefundProvider, order.RefundProviderTxID,
				api.OrderStatusRefundDisputed, true, ts,
			)
			if rErr != nil {
				return rErr
			}
			out = resOut
			return nil
		}

		// Dismiss: decrement wallet dispute refcounts and restore settled state.
		res, upErr := orderCol.UpdateOne(
			txCtx,
			datastore.And(datastore.Eq("_id", order.OrderID), datastore.Eq("status", api.OrderStatusRefundDisputed)),
			datastore.NewMutation().
				Set("status", api.OrderStatusSettled).
				Unset("disputeReason").
				Set("updatedAt", ts),
			false,
		)
		if upErr != nil {
			return upErr
		}
		if res.Matched != 1 {
			return api.ErrInvalidOrderState
		}
		for _, leg := range legs {
			if leg.amountCents <= 0 || isSystemAccount(leg.recipientAccountID) {
				continue
			}
			if _, err := walletCol.UpdateOne(
				txCtx,
				datastore.Eq("_id", walletKey(leg.recipientAccountID, order.Currency)),
				datastore.NewMutation().
					Inc("disputedRefundCount", int64(-1)).
					Inc("disputedEarningsCents", -leg.amountCents).
					Inc("version", int64(1)).
					Set("updatedAt", ts),
				false,
			); err != nil {
				return err
			}
		}
		if _, chUpErr := chargeCol.UpdateOne(
			txCtx,
			datastore.Eq("_id", order.OrderID),
			datastore.NewMutation().Set("status", api.OrderStatusSettled).Set("updatedAt", ts),
			false,
		); chUpErr != nil {
			return chUpErr
		}
		out = api.CallbackOutcome{
			OrderID:          order.OrderID,
			TxID:             order.TxID,
			EventID:          order.RefundEventID,
			Status:           api.OrderStatusSettled,
			GrossCents:       order.GrossCents,
			PlatformFeeCents: order.PlatformFeeCents,
			NetCents:         order.NetCents,
			Currency:         order.Currency,
			SplitApplied:     order.SplitApplied,
			Idempotent:       false,
			SettledAt:        order.SettledAt,
		}
		return nil
	})
	if err != nil {
		return api.CallbackOutcome{}, err
	}
	return out, nil
}
