package store

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
)

func (s *ReactionStore) mirrorCoinCredit(
	ctx context.Context,
	accountID, counterparty string,
	amount int64,
	reason, refKind, refID, idempotencyKey string,
	now int64,
) error {
	if s.Coins == nil || amount <= 0 {
		return nil
	}
	_, err := s.Coins.Credit(s.detachTx(ctx), CoinTransferInput{
		AccountID:      accountID,
		Counterparty:   counterparty,
		Amount:         amount,
		Reason:         reason,
		RefKind:        refKind,
		RefID:          refID,
		IdempotencyKey: idempotencyKey,
		Now:            now,
	})
	return err
}

func (s *ReactionStore) mirrorCoinDebit(
	ctx context.Context,
	accountID, counterparty string,
	amount int64,
	reason, refKind, refID, idempotencyKey string,
	now int64,
) error {
	if s.Coins == nil || amount <= 0 {
		return nil
	}
	_, err := s.Coins.Debit(s.detachTx(ctx), CoinTransferInput{
		AccountID:      accountID,
		Counterparty:   counterparty,
		Amount:         amount,
		Reason:         reason,
		RefKind:        refKind,
		RefID:          refID,
		IdempotencyKey: idempotencyKey,
		Now:            now,
	})
	return err
}

func (s *ReactionStore) readWalletBalance(ctx context.Context, walletsCol datastore.Collection, accountID string) (int64, error) {
	var row struct {
		Balance int64 `store:"balance"`
	}
	err := walletsCol.FindOne(ctx, datastore.Eq("_id", accountID), datastore.FindOneOptions{Projection: []string{"balance"}}, &row)
	if errors.Is(err, datastore.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return row.Balance, nil
}

// GetWallet reads the authenticated user's virtual coin wallet and creator accrual summary.
func (s *ReactionStore) GetWallet(ctx context.Context, accountID string, uid int64, now int64) (api.CoinWallet, error) {
	now = s.nowMilli(now)
	today := utcDateString(now)
	walletsCol, err := s.col(colCoinWallets)
	if err != nil {
		return api.CoinWallet{}, err
	}
	var doc coinWalletDoc
	err = walletsCol.FindOne(ctx, datastore.Eq("_id", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CoinWallet{
			AccountID:              accountID,
			UID:                    uid,
			DailyGrantClaimedToday: false,
		}, nil
	}
	if err != nil {
		return api.CoinWallet{}, err
	}
	outUID := doc.UID
	if outUID == 0 {
		outUID = uid
	}
	return api.CoinWallet{
		AccountID:              accountID,
		UID:                    outUID,
		Balance:                doc.Balance,
		TotalEarned:            doc.TotalEarned,
		TotalSpent:             doc.TotalSpent,
		CreatorExp:             doc.CreatorExp,
		CreatorRevenueWeight:   doc.CreatorRevenueWeight,
		LastDailyGrantDate:     doc.LastDailyGrantDate,
		DailyGrantClaimedToday: doc.LastDailyGrantDate != "" && doc.LastDailyGrantDate == today,
		UpdatedAt:              doc.UpdatedAt,
	}, nil
}

// GetWalletByUID resolves a target user by UID and returns their virtual coin wallet summary.
func (s *ReactionStore) GetWalletByUID(ctx context.Context, targetUID int64, now int64) (api.CoinWallet, error) {
	if s.Accounts == nil {
		return api.CoinWallet{}, api.ErrAccountDirectoryUnavailable
	}
	acct, found, err := s.Accounts.ByUID(s.detachTx(ctx), targetUID)
	if err != nil {
		return api.CoinWallet{}, err
	}
	if !found || acct.AccountID == "" {
		return api.CoinWallet{}, api.ErrUserNotFound
	}
	return s.GetWallet(ctx, acct.AccountID, targetUID, now)
}

// ClaimDailyGrant idempotently credits +1 coin once per UTC calendar day inside a transaction.
func (s *ReactionStore) ClaimDailyGrant(ctx context.Context, accountID string, uid int64, now int64) (api.DailyGrantResult, error) {
	now = s.nowMilli(now)
	grantDate := utcDateString(now)

	var out api.DailyGrantResult
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.DailyGrantResult{GrantDate: grantDate}
		walletsCol, colErr := s.col(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.col(colCoinLedger)
		if colErr != nil {
			return colErr
		}

		var existing coinWalletDoc
		findErr := walletsCol.FindOne(txCtx, datastore.Eq("_id", accountID), datastore.FindOneOptions{}, &existing)
		switch {
		case findErr == nil:
			if existing.LastDailyGrantDate == grantDate {
				out.Granted = false
				out.Amount = 0
				out.Balance = existing.Balance
				return nil
			}
			mut := datastore.NewMutation().
				Inc("balance", api.DailyGrantCoins).
				Inc("totalEarned", api.DailyGrantCoins).
				Set("lastDailyGrantDate", grantDate).
				Set("updatedAt", now)
			if uid > 0 {
				mut = mut.Set("uid", uid)
			}
			var updated coinWalletDoc
			upErr := walletsCol.FindOneAndUpdate(
				txCtx,
				datastore.And(
					datastore.Eq("_id", accountID),
					datastore.Ne("lastDailyGrantDate", grantDate),
				),
				mut,
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if errors.Is(upErr, datastore.ErrNotFound) {
				bal, balErr := s.readWalletBalance(txCtx, walletsCol, accountID)
				if balErr != nil {
					return balErr
				}
				out.Granted = false
				out.Amount = 0
				out.Balance = bal
				return nil
			}
			if upErr != nil {
				return upErr
			}
			out.Granted = true
			out.Amount = api.DailyGrantCoins
			out.Balance = updated.Balance

		case errors.Is(findErr, datastore.ErrNotFound):
			newDoc := coinWalletDoc{
				ID:                 accountID,
				AccountID:          accountID,
				UID:                uid,
				Balance:            api.DailyGrantCoins,
				TotalEarned:        api.DailyGrantCoins,
				LastDailyGrantDate: grantDate,
				UpdatedAt:          now,
			}
			if err := walletsCol.InsertOne(txCtx, newDoc); err != nil {
				return err
			}
			out.Granted = true
			out.Amount = api.DailyGrantCoins
			out.Balance = api.DailyGrantCoins

		default:
			return findErr
		}

		entryID, idErr := entropy.UUIDv7At(nil, time.UnixMilli(now))
		if idErr != nil {
			return idErr
		}
		return ledgerCol.InsertOne(txCtx, coinLedgerDoc{
			EntryID:      entryID,
			AccountID:    accountID,
			UID:          uid,
			Kind:         api.LedgerKindDailyGrant,
			Delta:        api.DailyGrantCoins,
			BalanceAfter: out.Balance,
			Reason:       "daily_grant:" + grantDate,
			CreatedAt:    now,
		})
	})
	if err != nil {
		return api.DailyGrantResult{}, err
	}
	if out.Granted {
		if mirrorErr := s.mirrorCoinCredit(
			ctx, accountID, "", out.Amount,
			"daily_active", "daily_grant", grantDate,
			"reactions:daily_grant:"+accountID+":"+grantDate, now,
		); mirrorErr != nil {
			return api.DailyGrantResult{}, mirrorErr
		}
	}
	return out, nil
}

// AdminGrantCoins atomically credits a target user's coin wallet and appends a coin ledger record.
func (s *ReactionStore) AdminGrantCoins(ctx context.Context, in api.AdminGrantInput) (api.AdminGrantResult, error) {
	if in.Amount < api.MinAdminGrantCoins || in.Amount > api.MaxAdminGrantCoins {
		return api.AdminGrantResult{}, api.ErrInvalidCoinAmount
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > api.MaxGrantReasonRunes {
		return api.AdminGrantResult{}, api.ErrInvalidCoinAmount
	}
	if s.Accounts == nil {
		return api.AdminGrantResult{}, api.ErrAccountDirectoryUnavailable
	}
	acct, found, err := s.Accounts.ByUID(s.detachTx(ctx), in.TargetUID)
	if err != nil {
		return api.AdminGrantResult{}, err
	}
	if !found || acct.AccountID == "" {
		return api.AdminGrantResult{}, api.ErrUserNotFound
	}
	now := s.nowMilli(in.Now)

	var out api.AdminGrantResult
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.AdminGrantResult{}
		walletsCol, colErr := s.col(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.col(colCoinLedger)
		if colErr != nil {
			return colErr
		}
		var updated coinWalletDoc
		upErr := walletsCol.FindOneAndUpdate(
			txCtx,
			datastore.Eq("_id", acct.AccountID),
			datastore.NewMutation().
				SetOnInsert("accountId", acct.AccountID).
				SetOnInsert("totalSpent", int64(0)).
				SetOnInsert("creatorExp", int64(0)).
				SetOnInsert("creatorRevenueWeight", int64(0)).
				SetOnInsert("lastDailyGrantDate", "").
				Inc("balance", in.Amount).
				Inc("totalEarned", in.Amount).
				Set("uid", acct.UID).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&updated,
		)
		if upErr != nil {
			return upErr
		}
		entryID, idErr := entropy.UUIDv7At(nil, time.UnixMilli(now))
		if idErr != nil {
			return idErr
		}
		if insErr := ledgerCol.InsertOne(txCtx, coinLedgerDoc{
			EntryID:               entryID,
			AccountID:             acct.AccountID,
			UID:                   acct.UID,
			Kind:                  api.LedgerKindAdminGrant,
			Delta:                 in.Amount,
			BalanceAfter:          updated.Balance,
			CounterpartyAccountID: in.AdminAccountID,
			Reason:                reason,
			CreatedAt:             now,
		}); insErr != nil {
			return insErr
		}
		out = api.AdminGrantResult{
			AccountID:     acct.AccountID,
			UID:           acct.UID,
			Amount:        in.Amount,
			Balance:       updated.Balance,
			TotalEarned:   updated.TotalEarned,
			LedgerEntryID: entryID,
			Reason:        reason,
			GrantedAt:     now,
		}
		return nil
	})
	if err != nil {
		return api.AdminGrantResult{}, err
	}
	if mirrorErr := s.mirrorCoinCredit(
		ctx, out.AccountID, in.AdminAccountID, out.Amount,
		"admin_grant", "admin_grant", out.LedgerEntryID,
		"reactions:admin_grant:"+out.LedgerEntryID, now,
	); mirrorErr != nil {
		return api.AdminGrantResult{}, mirrorErr
	}
	return out, nil
}

func (s *ReactionStore) creditCreatorMetrics(ctx context.Context, walletsCol datastore.Collection, ownerAccountID string, ownerUID, amount, now int64) (expAdded, weightAdded int64, err error) {
	if ownerAccountID == "" || amount <= 0 {
		return 0, 0, nil
	}
	expAdded = amount * api.CreatorExpPerCoin
	weightAdded = amount * api.RevenueWeightPerCoin
	mut := datastore.NewMutation().
		SetOnInsert("accountId", ownerAccountID).
		SetOnInsert("balance", int64(0)).
		SetOnInsert("totalEarned", int64(0)).
		SetOnInsert("totalSpent", int64(0)).
		SetOnInsert("lastDailyGrantDate", "").
		Inc("creatorExp", expAdded).
		Inc("creatorRevenueWeight", weightAdded).
		Set("updatedAt", now)
	if ownerUID > 0 {
		mut = mut.Set("uid", ownerUID)
	} else {
		mut = mut.SetOnInsert("uid", int64(0))
	}
	_, err = walletsCol.UpdateOne(ctx, datastore.Eq("_id", ownerAccountID), mut, true)
	if err != nil {
		return 0, 0, err
	}
	return expAdded, weightAdded, nil
}

func (s *ReactionStore) incrementCoinCounter(ctx context.Context, countsCol datastore.Collection, targetType, targetID string, amount, now int64) error {
	_, err := countsCol.UpdateOne(
		ctx,
		datastore.Eq("_id", countDocID(targetType, targetID)),
		datastore.NewMutation().
			SetOnInsert("targetType", targetType).
			SetOnInsert("targetId", targetID).
			SetOnInsert("likeCount", int64(0)).
			SetOnInsert("totalReactions", int64(0)).
			SetOnInsert("counts", datastore.Document{}).
			Inc("coinCount", amount).
			Set("updatedAt", now),
		true,
	)
	return err
}

// TipCoins atomically verifies coin cap & balance, debits the giver, records the gift and ledger,
// increments target coinCount, and credits creator EXP & revenue weight inside one transaction.
func (s *ReactionStore) TipCoins(ctx context.Context, in api.TipCoinsInput) (api.TipCoinsResult, error) {
	if in.Amount < api.MinTipCoins || in.Amount > api.MaxTipCoins {
		return api.TipCoinsResult{}, api.ErrInvalidCoinAmount
	}
	target, err := s.resolveTarget(ctx, in.TargetType, in.TargetRef, in.ActorAccountID)
	if err != nil {
		return api.TipCoinsResult{}, err
	}
	if target.OwnerAccountID != "" && target.OwnerAccountID == in.ActorAccountID {
		return api.TipCoinsResult{}, api.ErrCannotCoinOwnWork
	}
	if err := s.checkBlocked(ctx, in.ActorAccountID, target.OwnerAccountID, target.OwnerUID); err != nil {
		return api.TipCoinsResult{}, err
	}
	now := s.nowMilli(in.Now)

	var (
		totalGiven    int64
		newBalance    int64
		expAdded      int64
		weightAdded   int64
		ledgerEntryID string
	)
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		totalGiven = 0
		newBalance = 0
		expAdded = 0
		weightAdded = 0
		ledgerEntryID = ""

		walletsCol, colErr := s.col(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		giftsCol, colErr := s.col(colCoinGifts)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.col(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.col(colCoinLedger)
		if colErr != nil {
			return colErr
		}

		// 1. Check current cumulative gift amount for this (target, giver).
		var existingGift coinGiftDoc
		giftErr := giftsCol.FindOne(txCtx, datastore.And(
			datastore.Eq("targetType", target.Type),
			datastore.Eq("targetId", target.ID),
			datastore.Eq("accountId", in.ActorAccountID),
		), datastore.FindOneOptions{}, &existingGift)
		hasGift := false
		switch {
		case giftErr == nil:
			hasGift = true
			if existingGift.Amount+in.Amount > api.MaxCoinsPerTarget {
				return api.ErrCoinLimitReached
			}
		case errors.Is(giftErr, datastore.ErrNotFound):
			hasGift = false
		default:
			return giftErr
		}

		// 2. Atomically verify balance >= amount and debit wallet (acquires per-user document lock).
		var updatedWallet coinWalletDoc
		walletMut := datastore.NewMutation().
			Inc("balance", -in.Amount).
			Inc("totalSpent", in.Amount).
			Set("updatedAt", now)
		if in.ActorUID > 0 {
			walletMut = walletMut.Set("uid", in.ActorUID)
		}
		debitErr := walletsCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", in.ActorAccountID),
				datastore.Gte("balance", in.Amount),
			),
			walletMut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedWallet,
		)
		if errors.Is(debitErr, datastore.ErrNotFound) {
			return api.ErrInsufficientCoins
		}
		if debitErr != nil {
			return debitErr
		}
		newBalance = updatedWallet.Balance

		// 3. Persist per-target cumulative gift under cap guard.
		if hasGift {
			giftMut := datastore.NewMutation().
				Inc("amount", in.Amount).
				Set("lastCoinedAt", now)
			if target.OwnerAccountID != "" && existingGift.RecipientAccountID == "" {
				giftMut = giftMut.
					Set("recipientAccountId", target.OwnerAccountID).
					Set("recipientUid", target.OwnerUID)
			}
			res, upErr := giftsCol.UpdateOne(
				txCtx,
				datastore.And(
					datastore.Eq("targetType", target.Type),
					datastore.Eq("targetId", target.ID),
					datastore.Eq("accountId", in.ActorAccountID),
					datastore.Lte("amount", api.MaxCoinsPerTarget-in.Amount),
				),
				giftMut,
				false,
			)
			if upErr != nil {
				return upErr
			}
			if res.Matched == 0 {
				return api.ErrCoinLimitReached
			}
			totalGiven = existingGift.Amount + in.Amount
		} else {
			if insErr := giftsCol.InsertOne(txCtx, coinGiftDoc{
				AccountID:          in.ActorAccountID,
				UID:                in.ActorUID,
				TargetType:         target.Type,
				TargetID:           target.ID,
				RecipientAccountID: target.OwnerAccountID,
				RecipientUID:       target.OwnerUID,
				Amount:             in.Amount,
				FirstCoinedAt:      now,
				LastCoinedAt:       now,
			}); insErr != nil {
				return insErr
			}
			totalGiven = in.Amount
		}

		// 4. Increment pre-aggregated target coinCount.
		if err := s.incrementCoinCounter(txCtx, countsCol, target.Type, target.ID, in.Amount, now); err != nil {
			return err
		}

		// 5. Credit target creator's EXP (+10/coin) and revenue weight (+1/coin).
		if target.OwnerAccountID != "" && target.OwnerAccountID != in.ActorAccountID {
			expAdded, weightAdded, err = s.creditCreatorMetrics(txCtx, walletsCol, target.OwnerAccountID, target.OwnerUID, in.Amount, now)
			if err != nil {
				return err
			}
		}

		// 6. Append immutable coin ledger row.
		entryID, idErr := entropy.UUIDv7At(nil, time.UnixMilli(now))
		if idErr != nil {
			return idErr
		}
		ledgerEntryID = entryID
		return ledgerCol.InsertOne(txCtx, coinLedgerDoc{
			EntryID:               entryID,
			AccountID:             in.ActorAccountID,
			UID:                   in.ActorUID,
			Kind:                  api.LedgerKindTipDebit,
			Delta:                 -in.Amount,
			BalanceAfter:          newBalance,
			TargetType:            target.Type,
			TargetID:              target.ID,
			CounterpartyAccountID: target.OwnerAccountID,
			CreatedAt:             now,
		})
	})
	if err != nil {
		return api.TipCoinsResult{}, err
	}
	if mirrorErr := s.mirrorCoinDebit(
		ctx, in.ActorAccountID, target.OwnerAccountID, in.Amount,
		"tip", target.Type, target.ID,
		"reactions:tip:"+ledgerEntryID, now,
	); mirrorErr != nil {
		return api.TipCoinsResult{}, mirrorErr
	}

	s.invalidateSummary(target.Type, target.ID)
	summary, err := s.buildSummary(ctx, target.Type, target.ID, in.ActorAccountID, true)
	if err != nil {
		return api.TipCoinsResult{}, err
	}
	return api.TipCoinsResult{
		TargetType:         target.Type,
		TargetID:           target.ID,
		Amount:             in.Amount,
		TotalCoinsGiven:    totalGiven,
		Balance:            newBalance,
		CreatorExpAdded:    expAdded,
		RevenueWeightAdded: weightAdded,
		LedgerEntryID:      ledgerEntryID,
		Summary:            summary,
	}, nil
}
