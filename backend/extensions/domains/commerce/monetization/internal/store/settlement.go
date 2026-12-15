package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/config"
)

type resolvedLeg struct {
	recipientAccountID string
	role               string
	shareBps           int
	amountCents        int64
}

type orderSettledEventPayload struct {
	OrderID            string `json:"orderId"`
	TxID               string `json:"txId"`
	BuyerAccountID     string `json:"buyerAccountId"`
	RecipientAccountID string `json:"recipientAccountId"`
	Category           string `json:"category"`
	WorkKind           string `json:"workKind,omitempty"`
	WorkID             string `json:"workId,omitempty"`
	GrossCents         int64  `json:"grossCents"`
	PlatformFeeCents   int64  `json:"platformFeeCents"`
	NetCents           int64  `json:"netCents"`
	Currency           string `json:"currency"`
	SplitApplied       bool   `json:"splitApplied"`
	SettledAt          int64  `json:"settledAt"`
}

type splitLegEventPayload struct {
	RecipientAccountID string `json:"recipientAccountId"`
	Role               string `json:"role,omitempty"`
	ShareBps           int    `json:"shareBps"`
	AmountCents        int64  `json:"amountCents"`
}

type splitDistributedEventPayload struct {
	TxID        string                 `json:"txId"`
	OrderID     string                 `json:"orderId,omitempty"`
	AgreementID string                 `json:"agreementId,omitempty"`
	WorkKind    string                 `json:"workKind,omitempty"`
	WorkID      string                 `json:"workId,omitempty"`
	Category    string                 `json:"category"`
	NetCents    int64                  `json:"netCents"`
	Currency    string                 `json:"currency"`
	Legs        []splitLegEventPayload `json:"legs"`
}

// GetWalletBalance implements commerce.settlement@1.GetWalletBalance.
func (s *MonetizationStore) GetWalletBalance(ctx context.Context, accountID, currency string) (int64, error) {
	acct := strings.TrimSpace(accountID)
	if acct == "" {
		return 0, api.ErrInvalidInput
	}
	cur, err := s.resolveCurrency(ctx, currency)
	if err != nil {
		return 0, err
	}
	col, err := s.col(colWallets)
	if err != nil {
		return 0, err
	}
	var doc walletDoc
	err = col.FindOne(ctx, datastore.Eq("_id", walletKey(acct, cur)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return doc.BalanceCents, nil
}

// GetWalletAndLedger returns an account's wallet summary and paginated double-entry ledger entries.
func (s *MonetizationStore) GetWalletAndLedger(ctx context.Context, q api.WalletLedgerQuery) (api.Wallet, []api.LedgerEntry, int64, error) {
	acct := strings.TrimSpace(q.AccountID)
	if acct == "" {
		return api.Wallet{}, nil, 0, api.ErrInvalidInput
	}
	cur, err := s.resolveCurrency(ctx, q.Currency)
	if err != nil {
		return api.Wallet{}, nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)

	walletCol, err := s.col(colWallets)
	if err != nil {
		return api.Wallet{}, nil, 0, err
	}
	var wDoc walletDoc
	wErr := walletCol.FindOne(ctx, datastore.Eq("_id", walletKey(acct, cur)), datastore.FindOneOptions{}, &wDoc)
	var wallet api.Wallet
	switch {
	case wErr == nil:
		wallet = toWallet(wDoc)
	case errors.Is(wErr, datastore.ErrNotFound):
		wallet = api.Wallet{AccountID: acct, Currency: cur}
	default:
		return api.Wallet{}, nil, 0, wErr
	}

	ledgerCol, err := s.col(colLedgerEntries)
	if err != nil {
		return api.Wallet{}, nil, 0, err
	}
	filters := []datastore.Filter{
		datastore.Or(
			datastore.Eq("debitAccount", acct),
			datastore.Eq("creditAccount", acct),
		),
		datastore.Eq("currency", cur),
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		filters = append(filters, datastore.Eq("category", cat))
	}
	filter := datastore.And(filters...)

	total, err := ledgerCol.Count(ctx, filter)
	if err != nil {
		return api.Wallet{}, nil, 0, err
	}
	skip := int64((page - 1) * pageSize)
	var docs []ledgerEntryDoc
	if err := ledgerCol.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("entryId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return api.Wallet{}, nil, 0, err
	}
	entries := make([]api.LedgerEntry, 0, len(docs))
	for _, d := range docs {
		entries = append(entries, toLedgerEntry(d))
	}
	return wallet, entries, total, nil
}

// AdminCreditWallet atomically credits prepaid buyer balance for sandbox/admin top-up with strict idempotency.
func (s *MonetizationStore) AdminCreditWallet(ctx context.Context, in api.AdminCreditInput) (api.AdminCreditOutcome, error) {
	acct := strings.TrimSpace(in.TargetAccountID)
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if acct == "" {
		return api.AdminCreditOutcome{}, api.ErrInvalidInput
	}
	if in.AmountCents <= 0 {
		return api.AdminCreditOutcome{}, api.ErrInvalidAmount
	}
	if idemKey == "" || utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.AdminCreditOutcome{}, api.ErrInvalidIdempotencyKey
	}
	cur, err := s.resolveCurrency(ctx, in.Currency)
	if err != nil {
		return api.AdminCreditOutcome{}, err
	}

	var out api.AdminCreditOutcome
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.AdminCreditOutcome{}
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

		var existing paymentOrderDoc
		findErr := orderCol.FindOne(
			txCtx,
			datastore.And(datastore.Eq("buyerAccountId", api.SystemAccountTopup), datastore.Eq("idempotencyKey", idemKey)),
			datastore.FindOneOptions{},
			&existing,
		)
		if findErr == nil {
			if existing.RecipientAccountID != acct || existing.GrossCents != in.AmountCents || existing.Currency != cur || existing.PayMode != api.PayModeAdminCredit {
				return api.ErrIdempotencyConflict
			}
			out = api.AdminCreditOutcome{
				TxID:         existing.TxID,
				OrderID:      existing.OrderID,
				AccountID:    existing.RecipientAccountID,
				Currency:     existing.Currency,
				AmountCents:  existing.GrossCents,
				BalanceAfter: existing.BuyerBalanceAfter,
				Idempotent:   true,
				CreatedAt:    existing.CreatedAt,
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
		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}

		var updatedWallet walletDoc
		upErr := walletCol.FindOneAndUpdate(
			txCtx,
			datastore.Eq("_id", walletKey(acct, cur)),
			datastore.NewMutation().
				SetOnInsert("accountId", acct).
				SetOnInsert("currency", cur).
				SetOnInsert("frozenCents", int64(0)).
				SetOnInsert("earningsAvailableCents", int64(0)).
				SetOnInsert("totalDebitedCents", int64(0)).
				SetOnInsert("createdAt", now).
				Inc("balanceCents", in.AmountCents).
				Inc("totalCreditedCents", in.AmountCents).
				Inc("version", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&updatedWallet,
		)
		if upErr != nil {
			return upErr
		}

		orderDoc := paymentOrderDoc{
			ID:                 orderID,
			OrderID:            orderID,
			IdempotencyKey:     idemKey,
			TxID:               txID,
			BuyerAccountID:     api.SystemAccountTopup,
			RecipientAccountID: acct,
			Category:           api.CategoryAdminTopup,
			PayMode:            api.PayModeAdminCredit,
			Status:             api.OrderStatusSettled,
			GrossCents:         in.AmountCents,
			PlatformFeeCents:   0,
			NetCents:           in.AmountCents,
			Currency:           cur,
			CommissionBps:      0,
			BuyerBalanceAfter:  updatedWallet.BalanceCents,
			CreatedAt:          now,
			SettledAt:          now,
			UpdatedAt:          now,
		}
		if insErr := orderCol.InsertOne(txCtx, orderDoc); insErr != nil {
			return insErr
		}
		if err := appendLedgerTx(txCtx, ledgerCol, txID, api.SystemAccountTopup, acct, in.AmountCents, cur, api.CategoryAdminTopup, orderID, "", "", now); err != nil {
			return err
		}

		out = api.AdminCreditOutcome{
			TxID:         txID,
			OrderID:      orderID,
			AccountID:    acct,
			Currency:     cur,
			AmountCents:  in.AmountCents,
			BalanceAfter: updatedWallet.BalanceCents,
			Idempotent:   false,
			CreatedAt:    now,
		}
		return nil
	})
	if err != nil {
		return api.AdminCreditOutcome{}, err
	}
	return out, nil
}

// ChargeBuyer implements commerce.settlement@1.ChargeBuyer inside a single atomic transaction
// with conditional balance protection (zero overdraft), platform fee deduction, optional
// co-creator split routing, double-entry ledger writes, and strict idempotency.
func (s *MonetizationStore) ChargeBuyer(ctx context.Context, in api.ChargeBuyerInput) (api.SettlementResult, error) {
	buyer := strings.TrimSpace(in.BuyerAccountID)
	recipient := strings.TrimSpace(in.RecipientAccountID)
	category := strings.TrimSpace(in.Category)
	workKind := api.NormalizeWorkKind(in.WorkKind)
	workID := strings.TrimSpace(in.WorkID)
	orderID := strings.TrimSpace(in.OrderID)
	idemKey := strings.TrimSpace(in.IdempotencyKey)

	if buyer == "" || category == "" {
		return api.SettlementResult{}, api.ErrInvalidInput
	}
	if in.AmountCents <= 0 {
		return api.SettlementResult{}, api.ErrInvalidAmount
	}
	if utf8.RuneCountInString(idemKey) > maxKeyRunes || utf8.RuneCountInString(orderID) > maxKeyRunes {
		return api.SettlementResult{}, api.ErrInvalidIdempotencyKey
	}
	cur, err := s.resolveCurrency(ctx, in.Currency)
	if err != nil {
		return api.SettlementResult{}, err
	}
	feeCents, netCents, err := billing.ComputeFee(in.AmountCents, in.CommissionBps)
	if err != nil {
		return api.SettlementResult{}, api.ErrInvalidInput
	}
	if len(in.ExtraSplit) > 0 {
		if _, err := validateExtraSplit(in.ExtraSplit, netCents); err != nil {
			return api.SettlementResult{}, err
		}
	}

	var out api.SettlementResult
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SettlementResult{}
		var txErr error
		out, txErr = s.chargeBuyerTx(txCtx, chargeBuyerParams{
			orderID:            orderID,
			buyerAccountID:     buyer,
			recipientAccountID: recipient,
			workKind:           workKind,
			workID:             workID,
			category:           category,
			amountCents:        in.AmountCents,
			feeCents:           feeCents,
			netCents:           netCents,
			commissionBps:      in.CommissionBps,
			currency:           cur,
			extraSplit:         in.ExtraSplit,
			idempotencyKey:     idemKey,
			now:                s.nowMilli(in.Now),
		})
		return txErr
	})
	if err != nil {
		return api.SettlementResult{}, err
	}
	return out, nil
}

type chargeBuyerParams struct {
	orderID            string
	buyerAccountID     string
	recipientAccountID string
	workKind           string
	workID             string
	category           string
	amountCents        int64
	feeCents           int64
	netCents           int64
	commissionBps      int
	currency           string
	extraSplit         []api.SettlementLeg
	idempotencyKey     string
	now                int64
}

// The split digest covers normalized payout instructions, independent of leg order.
func (p chargeBuyerParams) splitHash() (string, error) {
	if len(p.extraSplit) == 0 {
		return "none", nil
	}
	legs, err := validateExtraSplit(p.extraSplit, p.netCents)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, leg := range legs {
		if _, err := fmt.Fprintf(h, "%q %q %d\n", leg.recipientAccountID, leg.role, leg.amountCents); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (p chargeBuyerParams) matchesTx(txCtx context.Context, splitLedgerCol datastore.Collection, order paymentOrderDoc, splitHash string) (bool, error) {
	if order.BuyerAccountID != p.buyerAccountID || order.RecipientAccountID != p.recipientAccountID ||
		order.GrossCents != p.amountCents || order.Currency != p.currency || order.CommissionBps != p.commissionBps ||
		order.WorkID != p.workID || order.WorkKind != p.workKind || order.Category != p.category || order.PayMode != api.PayModeWallet ||
		(p.orderID != "" && order.OrderID != p.orderID) || order.IdempotencyKey != p.idempotencyKey {
		return false, nil
	}
	if order.ExtraSplitHash == splitHash {
		return true, nil
	}
	if order.ExtraSplitHash != "" {
		return false, nil
	}
	// Pre-upgrade orders lacked ExtraSplitHash: allow "none" replays, and verify legacy ExtraSplit replays
	// against recorded split_ledger rows so both legitimate retries succeed and tampered splits conflict.
	if splitHash == "none" {
		return true, nil
	}
	if !order.SplitApplied {
		return false, nil
	}
	wantLegs, err := validateExtraSplit(p.extraSplit, p.netCents)
	if err != nil {
		return false, nil
	}
	var rows []splitLedgerDoc
	if err := splitLedgerCol.Find(txCtx, datastore.Eq("orderId", order.OrderID), datastore.FindOptions{}, &rows); err != nil {
		return false, err
	}
	if len(rows) != len(wantLegs) {
		return false, nil
	}
	gotLegs := make([]resolvedLeg, 0, len(rows))
	for _, r := range rows {
		gotLegs = append(gotLegs, resolvedLeg{recipientAccountID: r.RecipientAccountID, role: r.Role, amountCents: r.AmountCents})
	}
	slices.SortFunc(gotLegs, func(a, b resolvedLeg) int { return strings.Compare(a.recipientAccountID, b.recipientAccountID) })
	for i := range wantLegs {
		if gotLegs[i].recipientAccountID != wantLegs[i].recipientAccountID || gotLegs[i].amountCents != wantLegs[i].amountCents || gotLegs[i].role != wantLegs[i].role {
			return false, nil
		}
	}
	return true, nil
}

func (s *MonetizationStore) chargeBuyerTx(txCtx context.Context, p chargeBuyerParams) (api.SettlementResult, error) {
	orderCol, err := s.col(colPaymentOrders)
	if err != nil {
		return api.SettlementResult{}, err
	}
	walletCol, err := s.col(colWallets)
	if err != nil {
		return api.SettlementResult{}, err
	}
	ledgerCol, err := s.col(colLedgerEntries)
	if err != nil {
		return api.SettlementResult{}, err
	}
	splitAgreeCol, err := s.col(colSplitAgreements)
	if err != nil {
		return api.SettlementResult{}, err
	}
	splitLedgerCol, err := s.col(colSplitLedger)
	if err != nil {
		return api.SettlementResult{}, err
	}

	splitHash, err := p.splitHash()
	if err != nil {
		return api.SettlementResult{}, err
	}
	// Account-scoped idempotency checks by (buyerAccountId, idempotencyKey) and explicit orderID.
	if p.idempotencyKey != "" {
		var existing paymentOrderDoc
		findErr := orderCol.FindOne(
			txCtx,
			datastore.And(datastore.Eq("buyerAccountId", p.buyerAccountID), datastore.Eq("idempotencyKey", p.idempotencyKey)),
			datastore.FindOneOptions{},
			&existing,
		)
		if findErr == nil {
			ok, mErr := p.matchesTx(txCtx, splitLedgerCol, existing, splitHash)
			if mErr != nil {
				return api.SettlementResult{}, mErr
			}
			if !ok {
				return api.SettlementResult{}, api.ErrIdempotencyConflict
			}
			return paymentOrderToSettlementResult(existing, true), nil
		}
		if !errors.Is(findErr, datastore.ErrNotFound) {
			return api.SettlementResult{}, findErr
		}
	}
	if p.orderID != "" {
		var existing paymentOrderDoc
		findErr := orderCol.FindOne(txCtx, datastore.Eq("_id", p.orderID), datastore.FindOneOptions{}, &existing)
		if findErr == nil {
			ok, mErr := p.matchesTx(txCtx, splitLedgerCol, existing, splitHash)
			if mErr != nil {
				return api.SettlementResult{}, mErr
			}
			if !ok {
				return api.SettlementResult{}, api.ErrIdempotencyConflict
			}
			return paymentOrderToSettlementResult(existing, true), nil
		}
		if !errors.Is(findErr, datastore.ErrNotFound) {
			return api.SettlementResult{}, findErr
		}
	}

	orderID := p.orderID
	if orderID == "" {
		var idErr error
		orderID, idErr = newID(p.now)
		if idErr != nil {
			return api.SettlementResult{}, idErr
		}
	}
	txID, err := newID(p.now)
	if err != nil {
		return api.SettlementResult{}, err
	}

	// Atomic conditional debit enforcing balanceCents >= amountCents (zero overdraft).
	var buyerWallet walletDoc
	debErr := walletCol.FindOneAndUpdate(
		txCtx,
		datastore.And(
			datastore.Eq("_id", walletKey(p.buyerAccountID, p.currency)),
			datastore.Eq("accountId", p.buyerAccountID),
			datastore.Eq("currency", p.currency),
			datastore.Gte("balanceCents", p.amountCents),
		),
		datastore.NewMutation().
			Inc("balanceCents", -p.amountCents).
			Inc("totalDebitedCents", p.amountCents).
			Inc("version", int64(1)).
			Set("updatedAt", p.now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&buyerWallet,
	)
	if errors.Is(debErr, datastore.ErrNotFound) {
		// Under PostgreSQL READ COMMITTED, a concurrent duplicate ChargeBuyer may have just
		// committed and exhausted the buyer's wallet. Re-check idempotency before failing.
		if p.idempotencyKey != "" {
			var existing paymentOrderDoc
			if fErr := orderCol.FindOne(
				txCtx,
				datastore.And(datastore.Eq("buyerAccountId", p.buyerAccountID), datastore.Eq("idempotencyKey", p.idempotencyKey)),
				datastore.FindOneOptions{},
				&existing,
			); fErr == nil {
				ok, mErr := p.matchesTx(txCtx, splitLedgerCol, existing, splitHash)
				if mErr != nil {
					return api.SettlementResult{}, mErr
				}
				if !ok {
					return api.SettlementResult{}, api.ErrIdempotencyConflict
				}
				return paymentOrderToSettlementResult(existing, true), nil
			} else if !errors.Is(fErr, datastore.ErrNotFound) {
				return api.SettlementResult{}, fErr
			}
		}
		if p.orderID != "" {
			var existing paymentOrderDoc
			if fErr := orderCol.FindOne(txCtx, datastore.Eq("_id", p.orderID), datastore.FindOneOptions{}, &existing); fErr == nil {
				ok, mErr := p.matchesTx(txCtx, splitLedgerCol, existing, splitHash)
				if mErr != nil {
					return api.SettlementResult{}, mErr
				}
				if !ok {
					return api.SettlementResult{}, api.ErrIdempotencyConflict
				}
				return paymentOrderToSettlementResult(existing, true), nil
			} else if !errors.Is(fErr, datastore.ErrNotFound) {
				return api.SettlementResult{}, fErr
			}
		}
		return api.SettlementResult{}, api.ErrInsufficientFunds
	}
	if debErr != nil {
		return api.SettlementResult{}, debErr
	}

	// Platform fee ledger entry.
	if p.feeCents > 0 {
		if err := appendLedgerTx(txCtx, ledgerCol, txID, p.buyerAccountID, api.SystemAccountPlatformFee, p.feeCents, p.currency, p.category, orderID, p.workKind, p.workID, p.now); err != nil {
			return api.SettlementResult{}, err
		}
	}

	// Resolve recipient distribution (ExtraSplit > active SplitAgreement > single Recipient > platform revenue).
	legs, splitApplied, agreementID, err := resolvePayoutLegsTx(txCtx, splitAgreeCol, p.netCents, p.recipientAccountID, p.workKind, p.workID, p.extraSplit)
	if err != nil {
		return api.SettlementResult{}, err
	}
	if err := s.disburseLegsTx(txCtx, walletCol, ledgerCol, splitLedgerCol, disburseParams{
		txID:         txID,
		orderID:      orderID,
		debitAccount: p.buyerAccountID,
		category:     p.category,
		workKind:     p.workKind,
		workID:       p.workID,
		currency:     p.currency,
		netCents:     p.netCents,
		agreementID:  agreementID,
		splitApplied: splitApplied,
		legs:         legs,
		now:          p.now,
	}); err != nil {
		return api.SettlementResult{}, err
	}

	orderDoc := paymentOrderDoc{
		ExtraSplitHash:     splitHash,
		ID:                 orderID,
		OrderID:            orderID,
		IdempotencyKey:     p.idempotencyKey,
		TxID:               txID,
		BuyerAccountID:     p.buyerAccountID,
		RecipientAccountID: p.recipientAccountID,
		WorkKind:           p.workKind,
		WorkID:             p.workID,
		Category:           p.category,
		PayMode:            api.PayModeWallet,
		Status:             api.OrderStatusSettled,
		GrossCents:         p.amountCents,
		PlatformFeeCents:   p.feeCents,
		NetCents:           p.netCents,
		Currency:           p.currency,
		CommissionBps:      p.commissionBps,
		SplitApplied:       splitApplied,
		BuyerBalanceAfter:  buyerWallet.BalanceCents,
		CreatedAt:          p.now,
		SettledAt:          p.now,
		UpdatedAt:          p.now,
	}
	if err := orderCol.InsertOne(txCtx, orderDoc); err != nil {
		return api.SettlementResult{}, err
	}
	if err := s.publishEvent(txCtx, topicOrderSettled, orderID, p.now, orderSettledEventPayload{
		OrderID:            orderID,
		TxID:               txID,
		BuyerAccountID:     p.buyerAccountID,
		RecipientAccountID: p.recipientAccountID,
		Category:           p.category,
		WorkKind:           p.workKind,
		WorkID:             p.workID,
		GrossCents:         p.amountCents,
		PlatformFeeCents:   p.feeCents,
		NetCents:           p.netCents,
		Currency:           p.currency,
		SplitApplied:       splitApplied,
		SettledAt:          p.now,
	}); err != nil {
		return api.SettlementResult{}, err
	}

	return paymentOrderToSettlementResult(orderDoc, false), nil
}

// FreezeEscrow implements commerce.settlement@1.FreezeEscrow by atomically moving payer funds
// from balanceCents into frozenCents and recording a held escrow.
func (s *MonetizationStore) FreezeEscrow(ctx context.Context, in api.EscrowFreezeInput) (api.SettlementResult, error) {
	payer := strings.TrimSpace(in.PayerAccountID)
	category := strings.TrimSpace(in.Category)
	refID := strings.TrimSpace(in.RefID)
	escrowID := strings.TrimSpace(in.EscrowID)
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if payer == "" || category == "" {
		return api.SettlementResult{}, api.ErrInvalidInput
	}
	if in.AmountCents <= 0 {
		return api.SettlementResult{}, api.ErrInvalidAmount
	}
	if utf8.RuneCountInString(escrowID) > maxKeyRunes || utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.SettlementResult{}, api.ErrInvalidIdempotencyKey
	}
	cur, err := s.resolveCurrency(ctx, in.Currency)
	if err != nil {
		return api.SettlementResult{}, err
	}

	var out api.SettlementResult
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SettlementResult{}
		escrowCol, colErr := s.col(colEscrows)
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

		freezeMatches := func(existing escrowDoc) bool {
			return existing.PayerAccountID == payer && existing.HeldCents == in.AmountCents && existing.Currency == cur &&
				existing.Category == category && existing.RefID == refID
		}
		freezeReplay := func(existing escrowDoc) error {
			if !freezeMatches(existing) {
				return api.ErrIdempotencyConflict
			}
			out = api.SettlementResult{
				TxID:              existing.FreezeTxID,
				OrderID:           existing.EscrowID,
				Status:            existing.Status,
				GrossCents:        existing.HeldCents,
				PlatformFeeCents:  0,
				NetCents:          existing.HeldCents,
				Currency:          existing.Currency,
				BuyerBalanceAfter: existing.PayerBalanceAfter,
				Idempotent:        true,
			}
			return nil
		}

		if idemKey != "" {
			var existing escrowDoc
			findErr := escrowCol.FindOne(
				txCtx,
				datastore.And(datastore.Eq("payerAccountId", payer), datastore.Eq("freezeIdempotencyKey", idemKey)),
				datastore.FindOneOptions{},
				&existing,
			)
			if findErr == nil {
				return freezeReplay(existing)
			}
			if !errors.Is(findErr, datastore.ErrNotFound) {
				return findErr
			}
		}
		if escrowID != "" {
			var existing escrowDoc
			findErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", escrowID), datastore.FindOneOptions{}, &existing)
			if findErr == nil {
				return freezeReplay(existing)
			}
			if !errors.Is(findErr, datastore.ErrNotFound) {
				return findErr
			}
		}

		now := s.nowMilli(in.Now)
		eid := escrowID
		if eid == "" {
			var idErr error
			eid, idErr = newID(now)
			if idErr != nil {
				return idErr
			}
		}
		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}

		var updatedWallet walletDoc
		debErr := walletCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", walletKey(payer, cur)),
				datastore.Eq("accountId", payer),
				datastore.Eq("currency", cur),
				datastore.Gte("balanceCents", in.AmountCents),
			),
			datastore.NewMutation().
				Inc("balanceCents", -in.AmountCents).
				Inc("frozenCents", in.AmountCents).
				Inc("totalDebitedCents", in.AmountCents).
				Inc("version", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedWallet,
		)
		if errors.Is(debErr, datastore.ErrNotFound) {
			if idemKey != "" {
				var existing escrowDoc
				if fErr := escrowCol.FindOne(
					txCtx,
					datastore.And(datastore.Eq("payerAccountId", payer), datastore.Eq("freezeIdempotencyKey", idemKey)),
					datastore.FindOneOptions{},
					&existing,
				); fErr == nil {
					return freezeReplay(existing)
				} else if !errors.Is(fErr, datastore.ErrNotFound) {
					return fErr
				}
			}
			if escrowID != "" {
				var existing escrowDoc
				if fErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", escrowID), datastore.FindOneOptions{}, &existing); fErr == nil {
					return freezeReplay(existing)
				} else if !errors.Is(fErr, datastore.ErrNotFound) {
					return fErr
				}
			}
			return api.ErrInsufficientFunds
		}
		if debErr != nil {
			return debErr
		}

		doc := escrowDoc{
			ID:                   eid,
			EscrowID:             eid,
			PayerAccountID:       payer,
			Category:             category,
			RefID:                refID,
			Currency:             cur,
			Status:               api.EscrowStatusHeld,
			HeldCents:            in.AmountCents,
			ReleasedCents:        0,
			RefundedCents:        0,
			FreezeTxID:           txID,
			FreezeIdempotencyKey: idemKey,
			PayerBalanceAfter:    updatedWallet.BalanceCents,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		if insErr := escrowCol.InsertOne(txCtx, doc); insErr != nil {
			return insErr
		}
		if err := appendLedgerTx(txCtx, ledgerCol, txID, payer, api.SystemEscrowPrefix+eid, in.AmountCents, cur, category, eid, "", "", now); err != nil {
			return err
		}

		out = api.SettlementResult{
			TxID:              txID,
			OrderID:           eid,
			Status:            api.EscrowStatusHeld,
			GrossCents:        in.AmountCents,
			PlatformFeeCents:  0,
			NetCents:          in.AmountCents,
			Currency:          cur,
			BuyerBalanceAfter: updatedWallet.BalanceCents,
			Idempotent:        false,
		}
		return nil
	})
	if err != nil {
		return api.SettlementResult{}, err
	}
	return out, nil
}

// ReleaseEscrow implements commerce.settlement@1.ReleaseEscrow supporting full and partial milestone releases.
func (s *MonetizationStore) ReleaseEscrow(ctx context.Context, in api.EscrowReleaseInput) (api.SettlementResult, error) {
	escrowID := strings.TrimSpace(in.EscrowID)
	recipient := strings.TrimSpace(in.RecipientAccountID)
	workKind := api.NormalizeWorkKind(in.WorkKind)
	workID := strings.TrimSpace(in.WorkID)
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if escrowID == "" || recipient == "" {
		return api.SettlementResult{}, api.ErrInvalidInput
	}
	if in.AmountCents < 0 || in.CommissionBps < 0 || in.CommissionBps > billing.BasisPointsFull {
		return api.SettlementResult{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.SettlementResult{}, api.ErrInvalidIdempotencyKey
	}

	var out api.SettlementResult
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SettlementResult{}
		escrowCol, colErr := s.col(colEscrows)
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
		splitAgreeCol, colErr := s.col(colSplitAgreements)
		if colErr != nil {
			return colErr
		}
		splitLedgerCol, colErr := s.col(colSplitLedger)
		if colErr != nil {
			return colErr
		}

		var esc escrowDoc
		findErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", escrowID), datastore.FindOneOptions{}, &esc)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrEscrowNotFound
		}
		if findErr != nil {
			return findErr
		}

		replayRelease := func(doc escrowDoc) (bool, error) {
			if idemKey == "" {
				return false, nil
			}
			for _, op := range doc.Operations {
				if op.IdempotencyKey != idemKey {
					continue
				}
				// Backward compat for pre-upgrade escrowOpDoc missing RequestedAmount/Recipient metadata.
				amountMatches := (op.RequestedAmount != nil && *op.RequestedAmount == in.AmountCents) ||
					(op.RequestedAmount == nil && (in.AmountCents == 0 || in.AmountCents == op.GrossCents))
				metaMatches := op.RequestedAmount == nil || (op.Recipient == recipient && op.CommissionBps == in.CommissionBps && op.WorkKind == workKind && op.WorkID == workID)
				if op.Op != "release" || !amountMatches || !metaMatches {
					return false, api.ErrIdempotencyConflict
				}
				out = api.SettlementResult{
					TxID:              op.TxID,
					OrderID:           doc.EscrowID,
					Status:            op.StatusAfter,
					GrossCents:        op.GrossCents,
					PlatformFeeCents:  op.PlatformFeeCents,
					NetCents:          op.NetCents,
					Currency:          doc.Currency,
					BuyerBalanceAfter: op.BuyerBalanceAfter,
					SplitApplied:      op.SplitApplied,
					Idempotent:        true,
				}
				return true, nil
			}
			return false, nil
		}
		if replayed, rErr := replayRelease(esc); rErr != nil {
			return rErr
		} else if replayed {
			return nil
		}

		remaining := esc.HeldCents - esc.ReleasedCents - esc.RefundedCents
		if remaining <= 0 {
			return api.ErrInvalidEscrowState
		}
		releaseAmount := in.AmountCents
		if releaseAmount == 0 {
			releaseAmount = remaining
		}
		if releaseAmount > remaining {
			return api.ErrInvalidEscrowState
		}

		feeCents, netCents, feeErr := billing.ComputeFee(releaseAmount, in.CommissionBps)
		if feeErr != nil {
			return api.ErrInvalidInput
		}

		now := s.nowMilli(in.Now)
		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}

		// Atomically decrement payer's frozenCents.
		var payerWallet walletDoc
		frzErr := walletCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", walletKey(esc.PayerAccountID, esc.Currency)),
				datastore.Gte("frozenCents", releaseAmount),
			),
			datastore.NewMutation().
				Inc("frozenCents", -releaseAmount).
				Inc("version", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&payerWallet,
		)
		if errors.Is(frzErr, datastore.ErrNotFound) {
			// Concurrent duplicate release on PG READ COMMITTED may have decremented frozenCents.
			var latest escrowDoc
			if rErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", escrowID), datastore.FindOneOptions{}, &latest); rErr == nil {
				if replayed, repErr := replayRelease(latest); repErr != nil {
					return repErr
				} else if replayed {
					return nil
				}
			}
			return api.ErrInvalidEscrowState
		}
		if frzErr != nil {
			return frzErr
		}

		escrowAcct := api.SystemEscrowPrefix + esc.EscrowID
		if feeCents > 0 {
			if err := appendLedgerTx(txCtx, ledgerCol, txID, escrowAcct, api.SystemAccountPlatformFee, feeCents, esc.Currency, esc.Category, esc.EscrowID, workKind, workID, now); err != nil {
				return err
			}
		}

		legs, splitApplied, agreementID, err := resolvePayoutLegsTx(txCtx, splitAgreeCol, netCents, recipient, workKind, workID, nil)
		if err != nil {
			return err
		}
		if err := s.disburseLegsTx(txCtx, walletCol, ledgerCol, splitLedgerCol, disburseParams{
			txID:         txID,
			orderID:      esc.EscrowID,
			debitAccount: escrowAcct,
			category:     esc.Category,
			workKind:     workKind,
			workID:       workID,
			currency:     esc.Currency,
			netCents:     netCents,
			agreementID:  agreementID,
			splitApplied: splitApplied,
			legs:         legs,
			now:          now,
		}); err != nil {
			return err
		}

		newReleased := esc.ReleasedCents + releaseAmount
		newStatus := api.EscrowStatusPartiallyReleased
		if newReleased+esc.RefundedCents == esc.HeldCents {
			newStatus = api.EscrowStatusReleased
		}
		opRec := escrowOpDoc{
			IdempotencyKey: idemKey,
			Op:             "release", RequestedAmount: &in.AmountCents, Recipient: recipient, CommissionBps: in.CommissionBps, WorkKind: workKind, WorkID: workID,
			TxID:              txID,
			StatusAfter:       newStatus,
			GrossCents:        releaseAmount,
			PlatformFeeCents:  feeCents,
			NetCents:          netCents,
			BuyerBalanceAfter: payerWallet.BalanceCents,
			SplitApplied:      splitApplied,
			CreatedAt:         now,
		}
		res, upErr := escrowCol.UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("_id", esc.EscrowID),
				datastore.Eq("releasedCents", esc.ReleasedCents),
				datastore.Eq("refundedCents", esc.RefundedCents),
			),
			datastore.NewMutation().
				Set("status", newStatus).
				Set("releasedCents", newReleased).
				Set("updatedAt", now).
				Push("operations", opRec),
			false,
		)
		if upErr != nil {
			return upErr
		}
		if res.Matched != 1 {
			return errEscrowCASConflict
		}

		if err := s.publishEvent(txCtx, topicOrderSettled, esc.EscrowID, now, orderSettledEventPayload{
			OrderID:            esc.EscrowID,
			TxID:               txID,
			BuyerAccountID:     esc.PayerAccountID,
			RecipientAccountID: recipient,
			Category:           esc.Category,
			WorkKind:           workKind,
			WorkID:             workID,
			GrossCents:         releaseAmount,
			PlatformFeeCents:   feeCents,
			NetCents:           netCents,
			Currency:           esc.Currency,
			SplitApplied:       splitApplied,
			SettledAt:          now,
		}); err != nil {
			return err
		}

		out = api.SettlementResult{
			TxID:              txID,
			OrderID:           esc.EscrowID,
			Status:            newStatus,
			GrossCents:        releaseAmount,
			PlatformFeeCents:  feeCents,
			NetCents:          netCents,
			Currency:          esc.Currency,
			BuyerBalanceAfter: payerWallet.BalanceCents,
			SplitApplied:      splitApplied,
			Idempotent:        false,
		}
		return nil
	})
	if err != nil {
		return api.SettlementResult{}, err
	}
	return out, nil
}

// RefundEscrow implements commerce.settlement@1.RefundEscrow returning all or part of held escrow
// back to the payer's prepaid balanceCents.
func (s *MonetizationStore) RefundEscrow(ctx context.Context, in api.EscrowRefundInput) (api.SettlementResult, error) {
	escrowID := strings.TrimSpace(in.EscrowID)
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if escrowID == "" || in.AmountCents < 0 {
		return api.SettlementResult{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.SettlementResult{}, api.ErrInvalidIdempotencyKey
	}

	var out api.SettlementResult
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SettlementResult{}
		escrowCol, colErr := s.col(colEscrows)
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

		var esc escrowDoc
		findErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", escrowID), datastore.FindOneOptions{}, &esc)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrEscrowNotFound
		}
		if findErr != nil {
			return findErr
		}

		replayRefund := func(doc escrowDoc) (bool, error) {
			if idemKey == "" {
				return false, nil
			}
			for _, op := range doc.Operations {
				if op.IdempotencyKey != idemKey {
					continue
				}
				amountMatches := (op.RequestedAmount != nil && *op.RequestedAmount == in.AmountCents) ||
					(op.RequestedAmount == nil && (in.AmountCents == 0 || in.AmountCents == op.GrossCents))
				if op.Op != "refund" || !amountMatches {
					return false, api.ErrIdempotencyConflict
				}
				out = api.SettlementResult{
					TxID:              op.TxID,
					OrderID:           doc.EscrowID,
					Status:            op.StatusAfter,
					GrossCents:        op.GrossCents,
					PlatformFeeCents:  0,
					NetCents:          op.NetCents,
					Currency:          doc.Currency,
					BuyerBalanceAfter: op.BuyerBalanceAfter,
					Idempotent:        true,
				}
				return true, nil
			}
			return false, nil
		}
		if replayed, rErr := replayRefund(esc); rErr != nil {
			return rErr
		} else if replayed {
			return nil
		}

		remaining := esc.HeldCents - esc.ReleasedCents - esc.RefundedCents
		if remaining <= 0 {
			return api.ErrInvalidEscrowState
		}
		refundAmount := in.AmountCents
		if refundAmount == 0 {
			refundAmount = remaining
		}
		if refundAmount > remaining {
			return api.ErrInvalidEscrowState
		}

		now := s.nowMilli(in.Now)
		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}

		var payerWallet walletDoc
		refErr := walletCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", walletKey(esc.PayerAccountID, esc.Currency)),
				datastore.Gte("frozenCents", refundAmount),
			),
			datastore.NewMutation().
				Inc("frozenCents", -refundAmount).
				Inc("balanceCents", refundAmount).
				Inc("totalCreditedCents", refundAmount).
				Inc("version", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&payerWallet,
		)
		if errors.Is(refErr, datastore.ErrNotFound) {
			var latest escrowDoc
			if rErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", escrowID), datastore.FindOneOptions{}, &latest); rErr == nil {
				if replayed, repErr := replayRefund(latest); repErr != nil {
					return repErr
				} else if replayed {
					return nil
				}
			}
			return api.ErrInvalidEscrowState
		}
		if refErr != nil {
			return refErr
		}

		if err := appendLedgerTx(txCtx, ledgerCol, txID, api.SystemEscrowPrefix+esc.EscrowID, esc.PayerAccountID, refundAmount, esc.Currency, esc.Category, esc.EscrowID, "", "", now); err != nil {
			return err
		}

		newRefunded := esc.RefundedCents + refundAmount
		newStatus := esc.Status
		if esc.ReleasedCents+newRefunded == esc.HeldCents {
			newStatus = api.EscrowStatusRefunded
		} else if esc.ReleasedCents > 0 {
			newStatus = api.EscrowStatusPartiallyReleased
		}
		opRec := escrowOpDoc{
			IdempotencyKey: idemKey,
			Op:             "refund", RequestedAmount: &in.AmountCents,
			TxID:              txID,
			StatusAfter:       newStatus,
			GrossCents:        refundAmount,
			PlatformFeeCents:  0,
			NetCents:          refundAmount,
			BuyerBalanceAfter: payerWallet.BalanceCents,
			CreatedAt:         now,
		}
		res, upErr := escrowCol.UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("_id", esc.EscrowID),
				datastore.Eq("releasedCents", esc.ReleasedCents),
				datastore.Eq("refundedCents", esc.RefundedCents),
			),
			datastore.NewMutation().
				Set("status", newStatus).
				Set("refundedCents", newRefunded).
				Set("updatedAt", now).
				Push("operations", opRec),
			false,
		)
		if upErr != nil {
			return upErr
		}
		if res.Matched != 1 {
			return errEscrowCASConflict
		}

		out = api.SettlementResult{
			TxID:              txID,
			OrderID:           esc.EscrowID,
			Status:            newStatus,
			GrossCents:        refundAmount,
			PlatformFeeCents:  0,
			NetCents:          refundAmount,
			Currency:          esc.Currency,
			BuyerBalanceAfter: payerWallet.BalanceCents,
			Idempotent:        false,
		}
		return nil
	})
	if err != nil {
		return api.SettlementResult{}, err
	}
	return out, nil
}

// GetEscrow loads one escrow record by escrowId.
func (s *MonetizationStore) GetEscrow(ctx context.Context, escrowID string) (api.EscrowRecord, bool, error) {
	id := strings.TrimSpace(escrowID)
	if id == "" {
		return api.EscrowRecord{}, false, api.ErrInvalidInput
	}
	col, err := s.col(colEscrows)
	if err != nil {
		return api.EscrowRecord{}, false, err
	}
	var doc escrowDoc
	err = col.FindOne(ctx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.EscrowRecord{}, false, nil
	}
	if err != nil {
		return api.EscrowRecord{}, false, err
	}
	return toEscrowRecord(doc), true, nil
}

// ProcessPaymentCallback atomically settles, fails, or refunds a payment order verified by HMAC callback.
// Supports post-settlement refund callbacks governed by hot-reloaded monetization.refundInsufficientEarningsPolicy.
func (s *MonetizationStore) ProcessPaymentCallback(ctx context.Context, ver billing.CallbackVerification, now int64) (api.CallbackOutcome, error) {
	orderID := strings.TrimSpace(ver.OrderID)
	eventID := strings.TrimSpace(ver.EventID)
	status := strings.ToLower(strings.TrimSpace(ver.Status))
	provider := strings.TrimSpace(ver.Provider)
	providerTxID := strings.TrimSpace(ver.ProviderTxID)
	if orderID == "" || eventID == "" || ver.AmountCents <= 0 {
		return api.CallbackOutcome{}, api.ErrInvalidInput
	}
	switch status {
	case "paid", "failed", "refunded":
	default:
		return api.CallbackOutcome{}, api.ErrInvalidInput
	}
	cur, err := billing.NormalizeCurrency(ver.Currency)
	if err != nil {
		return api.CallbackOutcome{}, api.ErrInvalidCurrency
	}
	cfg := config.Load(ctx, s.RuntimeCfg)

	var out api.CallbackOutcome
	var notifyCharge *chargeDoc
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.CallbackOutcome{}
		notifyCharge = nil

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
		splitAgreeCol, colErr := s.col(colSplitAgreements)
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

		// 1. Check callbackEventId replay with full payload fingerprint verification.
		var byEvent paymentOrderDoc
		evErr := orderCol.FindOne(txCtx, datastore.Eq("callbackEventId", eventID), datastore.FindOneOptions{}, &byEvent)
		if evErr == nil {
			statusCompatible := false
			switch status {
			case "paid":
				// A settled order may later transition to refunded or refund_disputed via a distinct refundEventId.
				statusCompatible = byEvent.Status == api.OrderStatusSettled || byEvent.Status == api.OrderStatusRefunded || byEvent.Status == api.OrderStatusRefundDisputed
			case "failed":
				statusCompatible = byEvent.Status == api.OrderStatusFailed
			case "refunded":
				statusCompatible = byEvent.Status == api.OrderStatusRefunded || byEvent.Status == api.OrderStatusRefundDisputed
			}
			providerConflict := provider != "" && byEvent.Provider != "" && byEvent.Provider != provider
			providerTxConflict := providerTxID != "" && byEvent.ProviderTxID != "" && byEvent.ProviderTxID != providerTxID
			if byEvent.OrderID != orderID || byEvent.GrossCents != ver.AmountCents || byEvent.Currency != cur ||
				providerConflict || providerTxConflict || !statusCompatible {
				return api.ErrIdempotencyConflict
			}
			out = api.CallbackOutcome{
				OrderID:          byEvent.OrderID,
				TxID:             byEvent.TxID,
				EventID:          eventID,
				Status:           byEvent.Status,
				GrossCents:       byEvent.GrossCents,
				PlatformFeeCents: byEvent.PlatformFeeCents,
				NetCents:         byEvent.NetCents,
				Currency:         byEvent.Currency,
				SplitApplied:     byEvent.SplitApplied,
				Idempotent:       true,
				SettledAt:        byEvent.SettledAt,
			}
			return nil
		}
		if !errors.Is(evErr, datastore.ErrNotFound) {
			return evErr
		}

		// 2. Check refundEventId replay with full payload fingerprint verification.
		var byRefund paymentOrderDoc
		refEvErr := orderCol.FindOne(txCtx, datastore.Eq("refundEventId", eventID), datastore.FindOneOptions{}, &byRefund)
		if refEvErr == nil {
			providerConflict := provider != "" && byRefund.RefundProvider != "" && byRefund.RefundProvider != provider
			providerTxConflict := providerTxID != "" && byRefund.RefundProviderTxID != "" && byRefund.RefundProviderTxID != providerTxID
			if status != "refunded" || byRefund.OrderID != orderID || byRefund.GrossCents != ver.AmountCents || byRefund.Currency != cur ||
				providerConflict || providerTxConflict {
				return api.ErrIdempotencyConflict
			}
			txID := byRefund.RefundTxID
			if txID == "" {
				txID = byRefund.TxID
			}
			out = api.CallbackOutcome{
				OrderID:          byRefund.OrderID,
				TxID:             txID,
				EventID:          eventID,
				Status:           byRefund.Status,
				GrossCents:       byRefund.GrossCents,
				PlatformFeeCents: byRefund.PlatformFeeCents,
				NetCents:         byRefund.NetCents,
				Currency:         byRefund.Currency,
				SplitApplied:     byRefund.SplitApplied,
				Idempotent:       true,
				SettledAt:        byRefund.SettledAt,
			}
			return nil
		}
		if !errors.Is(refEvErr, datastore.ErrNotFound) {
			return refEvErr
		}

		var order paymentOrderDoc
		ordErr := orderCol.FindOne(txCtx, datastore.Eq("_id", orderID), datastore.FindOneOptions{}, &order)
		if errors.Is(ordErr, datastore.ErrNotFound) {
			return api.ErrOrderNotFound
		}
		if ordErr != nil {
			return ordErr
		}

		if order.GrossCents != ver.AmountCents || order.Currency != cur {
			return api.ErrAmountMismatch
		}

		ts := s.nowMilli(now)
		if ver.SettledAtMillis > 0 {
			ts = ver.SettledAtMillis
		}

		// Idempotent replay by orderId when order already reached target terminal state.
		if order.Status == api.OrderStatusSettled && status == "paid" {
			out = api.CallbackOutcome{
				OrderID:          order.OrderID,
				TxID:             order.TxID,
				EventID:          order.CallbackEventID,
				Status:           order.Status,
				GrossCents:       order.GrossCents,
				PlatformFeeCents: order.PlatformFeeCents,
				NetCents:         order.NetCents,
				Currency:         order.Currency,
				SplitApplied:     order.SplitApplied,
				Idempotent:       true,
				SettledAt:        order.SettledAt,
			}
			return nil
		}
		if (order.Status == api.OrderStatusRefunded || order.Status == api.OrderStatusRefundDisputed) && status == "refunded" {
			txID := order.RefundTxID
			if txID == "" {
				txID = order.TxID
			}
			evID := order.RefundEventID
			if evID == "" {
				evID = order.CallbackEventID
			}
			out = api.CallbackOutcome{
				OrderID:          order.OrderID,
				TxID:             txID,
				EventID:          evID,
				Status:           order.Status,
				GrossCents:       order.GrossCents,
				PlatformFeeCents: order.PlatformFeeCents,
				NetCents:         order.NetCents,
				Currency:         order.Currency,
				SplitApplied:     order.SplitApplied,
				Idempotent:       true,
				SettledAt:        order.SettledAt,
			}
			return nil
		}

		// Post-settlement refund callback: reverse ledger/earnings or open manual_review dispute per runtimecfg policy.
		if order.Status == api.OrderStatusSettled && status == "refunded" {
			resOut, rErr := s.handleSettledOrderRefundTx(
				txCtx,
				orderCol, walletCol, ledgerCol, splitLedgerCol, chargeCol, thankYouCol,
				order, eventID, provider, providerTxID, cfg.RefundInsufficientEarningsPolicy, ts,
			)
			if rErr != nil {
				return rErr
			}
			out = resOut
			return nil
		}

		if order.Status != api.OrderStatusPending {
			return api.ErrInvalidOrderState
		}

		if status == "failed" || status == "refunded" {
			targetStatus := api.OrderStatusFailed
			mut := datastore.NewMutation().
				Set("status", targetStatus).
				Set("provider", provider).
				Set("providerTxId", providerTxID).
				Set("callbackEventId", eventID).
				Set("updatedAt", ts)
			if status == "refunded" {
				targetStatus = api.OrderStatusRefunded
				mut = datastore.NewMutation().
					Set("status", targetStatus).
					Set("refundProvider", provider).
					Set("refundProviderTxId", providerTxID).
					Set("refundEventId", eventID).
					Set("refundedAt", ts).
					Set("updatedAt", ts)
			}
			res, upErr := orderCol.UpdateOne(
				txCtx,
				datastore.And(datastore.Eq("_id", order.OrderID), datastore.Eq("status", api.OrderStatusPending)),
				mut,
				false,
			)
			if upErr != nil {
				return upErr
			}
			if res.Matched != 1 {
				return api.ErrInvalidOrderState
			}
			if _, chUpErr := chargeCol.UpdateOne(
				txCtx,
				datastore.Eq("_id", order.OrderID),
				datastore.NewMutation().Set("status", targetStatus).Set("updatedAt", ts),
				false,
			); chUpErr != nil {
				return chUpErr
			}
			out = api.CallbackOutcome{
				OrderID:    order.OrderID,
				EventID:    eventID,
				Status:     targetStatus,
				GrossCents: order.GrossCents,
				Currency:   order.Currency,
				Idempotent: false,
			}
			return nil
		}

		if status != "paid" {
			return api.ErrInvalidInput
		}

		// status == "paid": atomically settle order, credit creator/splits, and update charge + thank-you boards.
		feeCents, netCents, feeErr := billing.ComputeFee(order.GrossCents, order.CommissionBps)
		if feeErr != nil {
			return api.ErrInvalidInput
		}
		txID, idErr := newID(ts)
		if idErr != nil {
			return idErr
		}

		if feeCents > 0 {
			if err := appendLedgerTx(txCtx, ledgerCol, txID, api.SystemAccountGateway, api.SystemAccountPlatformFee, feeCents, order.Currency, order.Category, order.OrderID, order.WorkKind, order.WorkID, ts); err != nil {
				return err
			}
		}

		legs, splitApplied, agreementID, legErr := resolvePayoutLegsTx(txCtx, splitAgreeCol, netCents, order.RecipientAccountID, order.WorkKind, order.WorkID, nil)
		if legErr != nil {
			return legErr
		}
		if err := s.disburseLegsTx(txCtx, walletCol, ledgerCol, splitLedgerCol, disburseParams{
			txID:         txID,
			orderID:      order.OrderID,
			debitAccount: api.SystemAccountGateway,
			category:     order.Category,
			workKind:     order.WorkKind,
			workID:       order.WorkID,
			currency:     order.Currency,
			netCents:     netCents,
			agreementID:  agreementID,
			splitApplied: splitApplied,
			legs:         legs,
			now:          ts,
		}); err != nil {
			return err
		}

		res, upErr := orderCol.UpdateOne(
			txCtx,
			datastore.And(datastore.Eq("_id", order.OrderID), datastore.Eq("status", api.OrderStatusPending)),
			datastore.NewMutation().
				Set("status", api.OrderStatusSettled).
				Set("txId", txID).
				Set("platformFeeCents", feeCents).
				Set("netCents", netCents).
				Set("splitApplied", splitApplied).
				Set("provider", provider).
				Set("providerTxId", providerTxID).
				Set("callbackEventId", eventID).
				Set("settledAt", ts).
				Set("updatedAt", ts),
			false,
		)
		if upErr != nil {
			return upErr
		}
		if res.Matched != 1 {
			return api.ErrInvalidOrderState
		}

		var ch chargeDoc
		chErr := chargeCol.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("_id", order.OrderID), datastore.Eq("status", api.OrderStatusPending)),
			datastore.NewMutation().
				Set("status", api.OrderStatusSettled).
				Set("txId", txID).
				Set("platformFeeCents", feeCents).
				Set("netCents", netCents).
				Set("splitApplied", splitApplied).
				Set("settledAt", ts).
				Set("updatedAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&ch,
		)
		if chErr == nil {
			if err := incrementThankYouAggTx(txCtx, thankYouCol, ch, ts); err != nil {
				return err
			}
			chCopy := ch
			notifyCharge = &chCopy
		} else if !errors.Is(chErr, datastore.ErrNotFound) {
			return chErr
		}

		if err := s.publishEvent(txCtx, topicOrderSettled, order.OrderID, ts, orderSettledEventPayload{
			OrderID:            order.OrderID,
			TxID:               txID,
			BuyerAccountID:     order.BuyerAccountID,
			RecipientAccountID: order.RecipientAccountID,
			Category:           order.Category,
			WorkKind:           order.WorkKind,
			WorkID:             order.WorkID,
			GrossCents:         order.GrossCents,
			PlatformFeeCents:   feeCents,
			NetCents:           netCents,
			Currency:           order.Currency,
			SplitApplied:       splitApplied,
			SettledAt:          ts,
		}); err != nil {
			return err
		}

		out = api.CallbackOutcome{
			OrderID:          order.OrderID,
			TxID:             txID,
			EventID:          eventID,
			Status:           api.OrderStatusSettled,
			GrossCents:       order.GrossCents,
			PlatformFeeCents: feeCents,
			NetCents:         netCents,
			Currency:         order.Currency,
			SplitApplied:     splitApplied,
			Idempotent:       false,
			SettledAt:        ts,
		}
		return nil
	})
	if err != nil {
		return api.CallbackOutcome{}, err
	}
	if notifyCharge != nil {
		s.notifyChargeSettled(ctx, *notifyCharge)
	}
	return out, nil
}

func validateExtraSplit(extra []api.SettlementLeg, netCents int64) ([]resolvedLeg, error) {
	byAcct := make(map[string]resolvedLeg, len(extra))
	var sum int64
	for _, l := range extra {
		acct := strings.TrimSpace(l.RecipientAccountID)
		if acct == "" || l.AmountCents <= 0 {
			return nil, api.ErrInvalidSplitRules
		}
		if l.AmountCents > math.MaxInt64-sum {
			return nil, api.ErrInvalidSplitRules
		}
		sum += l.AmountCents
		prev := byAcct[acct]
		prev.recipientAccountID = acct
		if prev.role == "" {
			prev.role = strings.TrimSpace(l.Role)
		}
		prev.amountCents += l.AmountCents
		byAcct[acct] = prev
	}
	if sum != netCents {
		return nil, api.ErrInvalidSplitRules
	}
	keys := make([]string, 0, len(byAcct))
	for k := range byAcct {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]resolvedLeg, 0, len(keys))
	for _, k := range keys {
		out = append(out, byAcct[k])
	}
	return out, nil
}

func resolvePayoutLegsTx(
	txCtx context.Context,
	splitAgreeCol datastore.Collection,
	netCents int64,
	recipientAccountID, workKind, workID string,
	extraSplit []api.SettlementLeg,
) ([]resolvedLeg, bool, string, error) {
	if netCents == 0 {
		return nil, false, "", nil
	}
	if len(extraSplit) > 0 {
		legs, err := validateExtraSplit(extraSplit, netCents)
		return legs, true, "", err
	}
	if workKind != "" && workID != "" {
		var agree splitAgreementDoc
		err := splitAgreeCol.FindOne(
			txCtx,
			datastore.And(
				datastore.Eq("workKind", workKind),
				datastore.Eq("workId", workID),
				datastore.Eq("status", api.SplitStatusActive),
			),
			datastore.FindOneOptions{},
			&agree,
		)
		if err == nil && len(agree.Rules) > 0 {
			rules := make([]billing.SplitRule, 0, len(agree.Rules))
			for _, r := range agree.Rules {
				rules = append(rules, billing.SplitRule{
					RecipientAccountID: r.AccountID,
					Role:               r.Role,
					ShareBps:           r.ShareBps,
				})
			}
			allocs, splitErr := billing.ComputeSplit(netCents, rules)
			if splitErr != nil {
				return nil, false, "", api.ErrInvalidSplitRules
			}
			legs := make([]resolvedLeg, 0, len(allocs))
			for _, a := range allocs {
				legs = append(legs, resolvedLeg{
					recipientAccountID: a.RecipientAccountID,
					role:               a.Role,
					shareBps:           a.ShareBps,
					amountCents:        a.AmountCents,
				})
			}
			slices.SortFunc(legs, func(a, b resolvedLeg) int {
				return strings.Compare(a.recipientAccountID, b.recipientAccountID)
			})
			return legs, true, agree.AgreementID, nil
		}
		if err != nil && !errors.Is(err, datastore.ErrNotFound) {
			return nil, false, "", err
		}
	}
	if recipientAccountID != "" {
		return []resolvedLeg{{
			recipientAccountID: recipientAccountID,
			role:               "primary",
			shareBps:           billing.BasisPointsFull,
			amountCents:        netCents,
		}}, false, "", nil
	}
	return []resolvedLeg{{
		recipientAccountID: api.SystemAccountPlatformRevenue,
		role:               "platform",
		shareBps:           billing.BasisPointsFull,
		amountCents:        netCents,
	}}, false, "", nil
}

type disburseParams struct {
	txID         string
	orderID      string
	debitAccount string
	category     string
	workKind     string
	workID       string
	currency     string
	netCents     int64
	agreementID  string
	splitApplied bool
	legs         []resolvedLeg
	now          int64
}

func (s *MonetizationStore) disburseLegsTx(
	txCtx context.Context,
	walletCol, ledgerCol, splitLedgerCol datastore.Collection,
	p disburseParams,
) error {
	var splitEventLegs []splitLegEventPayload
	for _, leg := range p.legs {
		if leg.amountCents <= 0 {
			continue
		}
		if !isSystemAccount(leg.recipientAccountID) {
			if err := creditCreatorEarningsTx(txCtx, walletCol, leg.recipientAccountID, p.currency, leg.amountCents, p.now); err != nil {
				return err
			}
		}
		if err := appendLedgerTx(txCtx, ledgerCol, p.txID, p.debitAccount, leg.recipientAccountID, leg.amountCents, p.currency, p.category, p.orderID, p.workKind, p.workID, p.now); err != nil {
			return err
		}
		if p.splitApplied && !isSystemAccount(leg.recipientAccountID) {
			splitEntryID, err := newID(p.now)
			if err != nil {
				return err
			}
			doc := splitLedgerDoc{
				ID:                 splitEntryID,
				SplitEntryID:       splitEntryID,
				TxID:               p.txID,
				OrderID:            p.orderID,
				AgreementID:        p.agreementID,
				WorkKind:           p.workKind,
				WorkID:             p.workID,
				Category:           p.category,
				RecipientAccountID: leg.recipientAccountID,
				Role:               leg.role,
				ShareBps:           leg.shareBps,
				GrossNetCents:      p.netCents,
				AmountCents:        leg.amountCents,
				Currency:           p.currency,
				CreatedAt:          p.now,
			}
			if err := splitLedgerCol.InsertOne(txCtx, doc); err != nil {
				return err
			}
			splitEventLegs = append(splitEventLegs, splitLegEventPayload{
				RecipientAccountID: leg.recipientAccountID,
				Role:               leg.role,
				ShareBps:           leg.shareBps,
				AmountCents:        leg.amountCents,
			})
		}
	}
	if p.splitApplied && len(splitEventLegs) > 0 {
		aggKey := p.orderID
		if aggKey == "" {
			aggKey = p.txID
		}
		if err := s.publishEvent(txCtx, topicSplitDistributed, aggKey, p.now, splitDistributedEventPayload{
			TxID:        p.txID,
			OrderID:     p.orderID,
			AgreementID: p.agreementID,
			WorkKind:    p.workKind,
			WorkID:      p.workID,
			Category:    p.category,
			NetCents:    p.netCents,
			Currency:    p.currency,
			Legs:        splitEventLegs,
		}); err != nil {
			return err
		}
	}
	return nil
}

func creditCreatorEarningsTx(txCtx context.Context, walletCol datastore.Collection, accountID, currency string, amountCents, now int64) error {
	_, err := walletCol.UpdateOne(
		txCtx,
		datastore.Eq("_id", walletKey(accountID, currency)),
		datastore.NewMutation().
			SetOnInsert("accountId", accountID).
			SetOnInsert("currency", currency).
			SetOnInsert("balanceCents", int64(0)).
			SetOnInsert("frozenCents", int64(0)).
			SetOnInsert("totalDebitedCents", int64(0)).
			SetOnInsert("createdAt", now).
			Inc("earningsAvailableCents", amountCents).
			Inc("totalCreditedCents", amountCents).
			Inc("version", int64(1)).
			Set("updatedAt", now),
		true,
	)
	return err
}

func appendLedgerTx(
	txCtx context.Context,
	ledgerCol datastore.Collection,
	txID, debitAccount, creditAccount string,
	amountCents int64,
	currency, category, orderID, workKind, workID string,
	now int64,
) error {
	entryID, err := newID(now)
	if err != nil {
		return err
	}
	doc := ledgerEntryDoc{
		ID:            entryID,
		EntryID:       entryID,
		TxID:          txID,
		DebitAccount:  debitAccount,
		CreditAccount: creditAccount,
		AmountCents:   amountCents,
		Currency:      currency,
		Category:      category,
		OrderID:       orderID,
		WorkKind:      workKind,
		WorkID:        workID,
		CreatedAt:     now,
	}
	return ledgerCol.InsertOne(txCtx, doc)
}

func paymentOrderToSettlementResult(d paymentOrderDoc, idempotent bool) api.SettlementResult {
	return api.SettlementResult{
		TxID:              d.TxID,
		OrderID:           d.OrderID,
		Status:            d.Status,
		GrossCents:        d.GrossCents,
		PlatformFeeCents:  d.PlatformFeeCents,
		NetCents:          d.NetCents,
		Currency:          d.Currency,
		BuyerBalanceAfter: d.BuyerBalanceAfter,
		SplitApplied:      d.SplitApplied,
		Idempotent:        idempotent,
	}
}

func anonymousSupporterKey(buyerAccountID string) string {
	sum := sha256.Sum256([]byte("monetization-anon-supporter\x00" + buyerAccountID))
	return "anon:" + hex.EncodeToString(sum[:12])
}
