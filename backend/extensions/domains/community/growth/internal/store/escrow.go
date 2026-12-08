package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

const maxEscrowKeyRunes = 128

type validatedEscrowHold struct {
	escrowID       string
	payerAccountID string
	amount         int64
	reason         string
	refKind        string
	refID          string
	idemKey        string
	now            int64
}

type validatedEscrowSettle struct {
	escrowID string
	payouts  []api.EscrowPayout
	total    int64
	idemKey  string
	now      int64
}

type validatedEscrowRefund struct {
	escrowID string
	idemKey  string
	now      int64
}

func validateEscrowHoldInput(in api.EscrowHoldInput) (validatedEscrowHold, error) {
	escrowID := strings.TrimSpace(in.EscrowID)
	if utf8.RuneCountInString(escrowID) > maxEscrowKeyRunes {
		return validatedEscrowHold{}, api.ErrInvalidInput
	}
	payerID := strings.TrimSpace(in.PayerAccountID)
	if payerID == "" {
		return validatedEscrowHold{}, api.ErrInvalidInput
	}
	if in.Amount <= 0 {
		return validatedEscrowHold{}, api.ErrInvalidCoinAmount
	}
	reason := api.NormalizeSlug(in.Reason)
	if !api.ValidCoinReason(reason) {
		return validatedEscrowHold{}, api.ErrInvalidCoinReason
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if utf8.RuneCountInString(idemKey) > maxEscrowKeyRunes {
		return validatedEscrowHold{}, api.ErrInvalidIdempotencyKey
	}
	return validatedEscrowHold{
		escrowID:       escrowID,
		payerAccountID: payerID,
		amount:         in.Amount,
		reason:         reason,
		refKind:        strings.TrimSpace(in.RefKind),
		refID:          strings.TrimSpace(in.RefID),
		idemKey:        idemKey,
		now:            in.Now,
	}, nil
}

// normalizeEscrowPayouts validates every payout share, merges duplicate recipient
// accounts safely with overflow guards, and returns shares sorted by recipient ID
// for deterministic lock ordering inside multi-document transactions.
func normalizeEscrowPayouts(raw []api.EscrowPayout) ([]api.EscrowPayout, int64, error) {
	if len(raw) == 0 {
		return nil, 0, api.ErrInvalidEscrowPayouts
	}
	byRecipient := make(map[string]int64, len(raw))
	var total int64
	for _, p := range raw {
		recipient := strings.TrimSpace(p.RecipientAccountID)
		if recipient == "" || p.Amount <= 0 {
			return nil, 0, api.ErrInvalidEscrowPayouts
		}
		if p.Amount > math.MaxInt64-total {
			return nil, 0, api.ErrInvalidEscrowPayouts
		}
		prev := byRecipient[recipient]
		if p.Amount > math.MaxInt64-prev {
			return nil, 0, api.ErrInvalidEscrowPayouts
		}
		byRecipient[recipient] = prev + p.Amount
		total += p.Amount
	}
	recipients := make([]string, 0, len(byRecipient))
	for r := range byRecipient {
		recipients = append(recipients, r)
	}
	slices.Sort(recipients)
	merged := make([]api.EscrowPayout, 0, len(recipients))
	for _, r := range recipients {
		merged = append(merged, api.EscrowPayout{
			RecipientAccountID: r,
			Amount:             byRecipient[r],
		})
	}
	return merged, total, nil
}

func validateEscrowSettleInput(in api.EscrowSettleInput) (validatedEscrowSettle, error) {
	escrowID := strings.TrimSpace(in.EscrowID)
	if escrowID == "" || utf8.RuneCountInString(escrowID) > maxEscrowKeyRunes {
		return validatedEscrowSettle{}, api.ErrInvalidInput
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if utf8.RuneCountInString(idemKey) > maxEscrowKeyRunes {
		return validatedEscrowSettle{}, api.ErrInvalidIdempotencyKey
	}
	payouts, total, err := normalizeEscrowPayouts(in.Payouts)
	if err != nil {
		return validatedEscrowSettle{}, err
	}
	return validatedEscrowSettle{
		escrowID: escrowID,
		payouts:  payouts,
		total:    total,
		idemKey:  idemKey,
		now:      in.Now,
	}, nil
}

func validateEscrowRefundInput(in api.EscrowRefundInput) (validatedEscrowRefund, error) {
	escrowID := strings.TrimSpace(in.EscrowID)
	if escrowID == "" || utf8.RuneCountInString(escrowID) > maxEscrowKeyRunes {
		return validatedEscrowRefund{}, api.ErrInvalidInput
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if utf8.RuneCountInString(idemKey) > maxEscrowKeyRunes {
		return validatedEscrowRefund{}, api.ErrInvalidIdempotencyKey
	}
	return validatedEscrowRefund{
		escrowID: escrowID,
		idemKey:  idemKey,
		now:      in.Now,
	}, nil
}

func checkEscrowConservation(escrowAmount, payoutSum int64) error {
	if escrowAmount <= 0 || payoutSum != escrowAmount {
		return api.ErrInvalidEscrowPayouts
	}
	return nil
}

func escrowCounterpartyAccount(escrowID string) string {
	return api.SystemEscrowPrefix + escrowID
}

func escrowJournalIdempotencyKey(op, escrowID, suffix string) string {
	raw := "escrow:" + op + ":" + escrowID
	if suffix != "" {
		raw += ":" + suffix
	}
	if utf8.RuneCountInString(raw) <= maxEscrowKeyRunes {
		return raw
	}
	sum := sha256.Sum256([]byte(op + "\x00" + escrowID + "\x00" + suffix))
	return "escrow:" + op + ":h:" + hex.EncodeToString(sum[:16])
}

// Hold implements growth.escrow@1.Hold by atomically debiting the payer's coin
// account, recording a held escrow in growth-coin-escrows, and appending a debit
// journal row whose credit counterparty is "system:escrow:<escrowId>".
func (s *GrowthStore) Hold(ctx context.Context, in api.EscrowHoldInput) (api.EscrowRecord, error) {
	v, err := validateEscrowHoldInput(in)
	if err != nil {
		return api.EscrowRecord{}, err
	}

	var out api.EscrowRecord
	replay := func(existing coinEscrowDoc) error {
		if (v.escrowID != "" && existing.EscrowID != v.escrowID) || existing.PayerAccountID != v.payerAccountID ||
			existing.Amount != v.amount || existing.Reason != v.reason || existing.RefKind != v.refKind || existing.RefID != v.refID ||
			(v.idemKey != "" && existing.HoldIdempotencyKey != v.idemKey) {
			return api.ErrInvalidIdempotencyKey
		}
		out = toEscrowRecord(existing, true)
		return nil
	}
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.EscrowRecord{}

		escrowCol, colErr := s.colPrimary(colCoinEscrows)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colCoinAccounts)
		if colErr != nil {
			return colErr
		}
		journalCol, colErr := s.colPrimary(colCoinJournal)
		if colErr != nil {
			return colErr
		}

		if v.idemKey != "" {
			var existing coinEscrowDoc
			findErr := escrowCol.FindOne(txCtx, datastore.Eq("holdIdempotencyKey", v.idemKey), datastore.FindOneOptions{}, &existing)
			if findErr == nil {
				return replay(existing)
			}
			if !errors.Is(findErr, datastore.ErrNotFound) {
				return findErr
			}
		}
		if v.escrowID != "" {
			var existing coinEscrowDoc
			findErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", v.escrowID), datastore.FindOneOptions{}, &existing)
			if findErr == nil {
				return replay(existing)
			}
			if !errors.Is(findErr, datastore.ErrNotFound) {
				return findErr
			}
		}

		now := s.nowMilli(v.now)
		escrowID := v.escrowID
		if escrowID == "" {
			var idErr error
			escrowID, idErr = newID(now)
			if idErr != nil {
				return idErr
			}
		}

		var updatedAcct coinAccountDoc
		upErr := acctCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", v.payerAccountID),
				datastore.Eq("accountId", v.payerAccountID),
				datastore.Gte("balance", v.amount),
			),
			datastore.NewMutation().
				Inc("balance", -v.amount).
				Inc("totalDebited", v.amount).
				Inc("version", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedAcct,
		)
		if errors.Is(upErr, datastore.ErrNotFound) {
			// Under PostgreSQL READ COMMITTED, a concurrent duplicate Hold may have just
			// committed and consumed the payer's balance. Re-check idempotency before failing.
			if v.idemKey != "" {
				var existing coinEscrowDoc
				if fErr := escrowCol.FindOne(txCtx, datastore.Eq("holdIdempotencyKey", v.idemKey), datastore.FindOneOptions{}, &existing); fErr == nil {
					return replay(existing)
				} else if !errors.Is(fErr, datastore.ErrNotFound) {
					return fErr
				}
			}
			if v.escrowID != "" {
				var existing coinEscrowDoc
				if fErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", v.escrowID), datastore.FindOneOptions{}, &existing); fErr == nil {
					return replay(existing)
				} else if !errors.Is(fErr, datastore.ErrNotFound) {
					return fErr
				}
			}
			return api.ErrInsufficientCoins
		}
		if upErr != nil {
			return upErr
		}

		escrowDoc := coinEscrowDoc{
			ID:                 escrowID,
			EscrowID:           escrowID,
			PayerAccountID:     v.payerAccountID,
			Amount:             v.amount,
			Reason:             v.reason,
			RefKind:            v.refKind,
			RefID:              v.refID,
			Status:             api.EscrowStatusHeld,
			HoldIdempotencyKey: v.idemKey,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if insErr := escrowCol.InsertOne(txCtx, escrowDoc); insErr != nil {
			return insErr
		}

		entryID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		journalDoc := coinJournalDoc{
			EntryID:        entryID,
			TxID:           txID,
			DebitAccount:   v.payerAccountID,
			CreditAccount:  escrowCounterpartyAccount(escrowID),
			AccountID:      v.payerAccountID,
			Direction:      api.CoinDirectionDebit,
			Amount:         v.amount,
			Reason:         v.reason,
			RefKind:        v.refKind,
			RefID:          v.refID,
			BalanceAfter:   updatedAcct.Balance,
			IdempotencyKey: escrowJournalIdempotencyKey("hold", escrowID, ""),
			CreatedAt:      now,
		}
		if insErr := journalCol.InsertOne(txCtx, journalDoc); insErr != nil {
			return insErr
		}

		out = toEscrowRecord(escrowDoc, false)
		return nil
	})
	if err != nil {
		return api.EscrowRecord{}, err
	}
	return out, nil
}

// Settle implements growth.escrow@1.Settle by atomically transitioning a held
// escrow to "settled", enforcing exact coin conservation across merged payouts,
// crediting every recipient's coin account, and appending double-entry credit
// journal rows from "system:escrow:<escrowId>".
func (s *GrowthStore) Settle(ctx context.Context, in api.EscrowSettleInput) (api.EscrowRecord, error) {
	v, err := validateEscrowSettleInput(in)
	if err != nil {
		return api.EscrowRecord{}, err
	}

	payoutDocs := make([]escrowPayoutDoc, 0, len(v.payouts))
	for _, p := range v.payouts {
		payoutDocs = append(payoutDocs, escrowPayoutDoc{
			RecipientAccountID: p.RecipientAccountID,
			Amount:             p.Amount,
		})
	}

	var out api.EscrowRecord
	replay := func(existing coinEscrowDoc) error {
		if existing.EscrowID != v.escrowID {
			return api.ErrInvalidIdempotencyKey
		}
		if v.idemKey == "" || existing.Status != api.EscrowStatusSettled || existing.SettleIdempotencyKey != v.idemKey {
			return api.ErrEscrowAlreadySettled
		}
		if existing.Amount != v.total || !slices.Equal(existing.Payouts, payoutDocs) {
			return api.ErrInvalidIdempotencyKey
		}
		out = toEscrowRecord(existing, true)
		return nil
	}
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.EscrowRecord{}

		escrowCol, colErr := s.colPrimary(colCoinEscrows)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colCoinAccounts)
		if colErr != nil {
			return colErr
		}
		journalCol, colErr := s.colPrimary(colCoinJournal)
		if colErr != nil {
			return colErr
		}

		if v.idemKey != "" {
			var existing coinEscrowDoc
			findErr := escrowCol.FindOne(txCtx, datastore.Eq("settleIdempotencyKey", v.idemKey), datastore.FindOneOptions{}, &existing)
			if findErr == nil {
				return replay(existing)
			}
			if !errors.Is(findErr, datastore.ErrNotFound) {
				return findErr
			}
		}

		var current coinEscrowDoc
		findErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", v.escrowID), datastore.FindOneOptions{}, &current)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrEscrowNotFound
		}
		if findErr != nil {
			return findErr
		}
		if current.Status != api.EscrowStatusHeld {
			return replay(current)
		}
		if consErr := checkEscrowConservation(current.Amount, v.total); consErr != nil {
			return consErr
		}

		now := s.nowMilli(v.now)
		mut := datastore.NewMutation().
			Set("status", api.EscrowStatusSettled).
			Set("payouts", payoutDocs).
			Set("settledAt", now).
			Set("updatedAt", now)
		if v.idemKey != "" {
			mut = mut.Set("settleIdempotencyKey", v.idemKey)
		}
		var updated coinEscrowDoc
		upErr := escrowCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", v.escrowID),
				datastore.Eq("escrowId", v.escrowID),
				datastore.Eq("status", api.EscrowStatusHeld),
				datastore.Eq("amount", v.total),
			),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(upErr, datastore.ErrNotFound) {
			var reread coinEscrowDoc
			reErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", v.escrowID), datastore.FindOneOptions{}, &reread)
			if errors.Is(reErr, datastore.ErrNotFound) {
				return api.ErrEscrowNotFound
			}
			if reErr != nil {
				return reErr
			}
			if reread.Status != api.EscrowStatusHeld {
				return replay(reread)
			}
			return api.ErrInvalidEscrowPayouts
		}
		if upErr != nil {
			return upErr
		}

		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		escrowAcct := escrowCounterpartyAccount(v.escrowID)
		for _, p := range v.payouts {
			var updatedAcct coinAccountDoc
			if credErr := acctCol.FindOneAndUpdate(
				txCtx,
				datastore.Eq("_id", p.RecipientAccountID),
				datastore.NewMutation().
					SetOnInsert("accountId", p.RecipientAccountID).
					SetOnInsert("totalDebited", int64(0)).
					Inc("balance", p.Amount).
					Inc("totalCredited", p.Amount).
					Inc("version", int64(1)).
					Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
				&updatedAcct,
			); credErr != nil {
				return credErr
			}

			entryID, entryErr := newID(now)
			if entryErr != nil {
				return entryErr
			}
			journalDoc := coinJournalDoc{
				EntryID:        entryID,
				TxID:           txID,
				DebitAccount:   escrowAcct,
				CreditAccount:  p.RecipientAccountID,
				AccountID:      p.RecipientAccountID,
				Direction:      api.CoinDirectionCredit,
				Amount:         p.Amount,
				Reason:         updated.Reason,
				RefKind:        updated.RefKind,
				RefID:          updated.RefID,
				BalanceAfter:   updatedAcct.Balance,
				IdempotencyKey: escrowJournalIdempotencyKey("settle", v.escrowID, p.RecipientAccountID),
				CreatedAt:      now,
			}
			if insErr := journalCol.InsertOne(txCtx, journalDoc); insErr != nil {
				return insErr
			}
		}

		out = toEscrowRecord(updated, false)
		return nil
	})
	if err != nil {
		return api.EscrowRecord{}, err
	}
	return out, nil
}

// Refund implements growth.escrow@1.Refund by atomically transitioning a held
// escrow to "refunded", restoring the full held amount to the payer's coin
// account, and appending a credit journal row from "system:escrow:<escrowId>".
func (s *GrowthStore) Refund(ctx context.Context, in api.EscrowRefundInput) (api.EscrowRecord, error) {
	v, err := validateEscrowRefundInput(in)
	if err != nil {
		return api.EscrowRecord{}, err
	}

	var out api.EscrowRecord
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.EscrowRecord{}

		escrowCol, colErr := s.colPrimary(colCoinEscrows)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colCoinAccounts)
		if colErr != nil {
			return colErr
		}
		journalCol, colErr := s.colPrimary(colCoinJournal)
		if colErr != nil {
			return colErr
		}

		if v.idemKey != "" {
			var existing coinEscrowDoc
			findErr := escrowCol.FindOne(txCtx, datastore.Eq("settleIdempotencyKey", v.idemKey), datastore.FindOneOptions{}, &existing)
			if findErr == nil {
				if existing.EscrowID != v.escrowID {
					return api.ErrInvalidIdempotencyKey
				}
				if existing.Status != api.EscrowStatusRefunded {
					return api.ErrEscrowAlreadySettled
				}
				out = toEscrowRecord(existing, true)
				return nil
			}
			if !errors.Is(findErr, datastore.ErrNotFound) {
				return findErr
			}
		}

		now := s.nowMilli(v.now)
		mut := datastore.NewMutation().
			Set("status", api.EscrowStatusRefunded).
			Set("settledAt", now).
			Set("updatedAt", now)
		if v.idemKey != "" {
			mut = mut.Set("settleIdempotencyKey", v.idemKey)
		}
		var updated coinEscrowDoc
		upErr := escrowCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", v.escrowID),
				datastore.Eq("escrowId", v.escrowID),
				datastore.Eq("status", api.EscrowStatusHeld),
			),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(upErr, datastore.ErrNotFound) {
			var existing coinEscrowDoc
			reErr := escrowCol.FindOne(txCtx, datastore.Eq("_id", v.escrowID), datastore.FindOneOptions{}, &existing)
			if errors.Is(reErr, datastore.ErrNotFound) {
				return api.ErrEscrowNotFound
			}
			if reErr != nil {
				return reErr
			}
			if v.idemKey != "" && existing.SettleIdempotencyKey == v.idemKey && existing.Status == api.EscrowStatusRefunded {
				out = toEscrowRecord(existing, true)
				return nil
			}
			return api.ErrEscrowAlreadySettled
		}
		if upErr != nil {
			return upErr
		}

		var updatedAcct coinAccountDoc
		if credErr := acctCol.FindOneAndUpdate(
			txCtx,
			datastore.Eq("_id", updated.PayerAccountID),
			datastore.NewMutation().
				SetOnInsert("accountId", updated.PayerAccountID).
				SetOnInsert("totalDebited", int64(0)).
				Inc("balance", updated.Amount).
				Inc("totalCredited", updated.Amount).
				Inc("version", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&updatedAcct,
		); credErr != nil {
			return credErr
		}

		entryID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		journalDoc := coinJournalDoc{
			EntryID:        entryID,
			TxID:           txID,
			DebitAccount:   escrowCounterpartyAccount(v.escrowID),
			CreditAccount:  updated.PayerAccountID,
			AccountID:      updated.PayerAccountID,
			Direction:      api.CoinDirectionCredit,
			Amount:         updated.Amount,
			Reason:         updated.Reason,
			RefKind:        updated.RefKind,
			RefID:          updated.RefID,
			BalanceAfter:   updatedAcct.Balance,
			IdempotencyKey: escrowJournalIdempotencyKey("refund", v.escrowID, ""),
			CreatedAt:      now,
		}
		if insErr := journalCol.InsertOne(txCtx, journalDoc); insErr != nil {
			return insErr
		}

		out = toEscrowRecord(updated, false)
		return nil
	})
	if err != nil {
		return api.EscrowRecord{}, err
	}
	return out, nil
}

// GetEscrow implements growth.escrow@1.GetEscrow.
func (s *GrowthStore) GetEscrow(ctx context.Context, escrowID string) (api.EscrowRecord, bool, error) {
	escrowID = strings.TrimSpace(escrowID)
	if escrowID == "" || utf8.RuneCountInString(escrowID) > maxEscrowKeyRunes {
		return api.EscrowRecord{}, false, api.ErrInvalidInput
	}
	col, err := s.colPrimary(colCoinEscrows)
	if err != nil {
		return api.EscrowRecord{}, false, err
	}
	var doc coinEscrowDoc
	err = col.FindOne(ctx, datastore.Eq("_id", escrowID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.EscrowRecord{}, false, nil
	}
	if err != nil {
		return api.EscrowRecord{}, false, err
	}
	return toEscrowRecord(doc, false), true, nil
}

// ListEscrows reads a bounded page of the primary ledger for one origin.
func (s *GrowthStore) ListEscrows(ctx context.Context, reason, refKind, afterID string, createdBefore int64, limit int) ([]api.EscrowRecord, error) {
	if !api.ValidCoinReason(reason) || strings.TrimSpace(refKind) == "" || limit < 1 || limit > 500 {
		return nil, api.ErrInvalidInput
	}
	col, err := s.colPrimary(colCoinEscrows)
	if err != nil {
		return nil, err
	}
	var rows []coinEscrowDoc
	err = col.Find(ctx, datastore.And(datastore.Eq("reason", reason), datastore.Eq("refKind", refKind),
		datastore.Gt("escrowId", afterID), datastore.Lte("createdAt", createdBefore)),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("escrowId")}, Limit: int64(limit)}, &rows)
	if err != nil {
		return nil, err
	}
	out := make([]api.EscrowRecord, 0, len(rows))
	for _, d := range rows {
		out = append(out, toEscrowRecord(d, false))
	}
	return out, nil
}

// ListHeldEscrows reads a bounded page of active ("held") escrows for one origin so
// orphan/stuck-hold reconciliation is never starved behind historical settled rows.
func (s *GrowthStore) ListHeldEscrows(ctx context.Context, reason, refKind, afterID string, createdBefore int64, limit int) ([]api.EscrowRecord, error) {
	if !api.ValidCoinReason(reason) || strings.TrimSpace(refKind) == "" || limit < 1 || limit > 500 {
		return nil, api.ErrInvalidInput
	}
	col, err := s.colPrimary(colCoinEscrows)
	if err != nil {
		return nil, err
	}
	var rows []coinEscrowDoc
	err = col.Find(ctx, datastore.And(
		datastore.Eq("reason", reason),
		datastore.Eq("refKind", refKind),
		datastore.Eq("status", api.EscrowStatusHeld),
		datastore.Gt("escrowId", afterID),
		datastore.Lte("createdAt", createdBefore),
	), datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("escrowId")}, Limit: int64(limit)}, &rows)
	if err != nil {
		return nil, err
	}
	out := make([]api.EscrowRecord, 0, len(rows))
	for _, d := range rows {
		out = append(out, toEscrowRecord(d, false))
	}
	return out, nil
}
