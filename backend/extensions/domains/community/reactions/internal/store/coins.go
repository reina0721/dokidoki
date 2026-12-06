package store

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	_, err := s.Coins.Credit(ctx, CoinTransferInput{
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
	_, err := s.Coins.Debit(ctx, CoinTransferInput{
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

func (s *ReactionStore) readWalletBalance(ctx context.Context, walletsCol *mongo.Collection, accountID string) (int64, error) {
	var row struct {
		Balance int64 `bson:"balance"`
	}
	err := walletsCol.FindOne(ctx, bson.M{"_id": accountID}, options.FindOne().SetProjection(bson.M{"balance": 1})).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	walletsCol, err := s.colPrimary(colCoinWallets)
	if err != nil {
		return api.CoinWallet{}, err
	}
	var doc coinWalletDoc
	err = walletsCol.FindOne(ctx, bson.M{"_id": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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

// ClaimDailyGrant idempotently credits +1 coin once per UTC calendar day inside a transaction.
func (s *ReactionStore) ClaimDailyGrant(ctx context.Context, accountID string, uid int64, now int64) (api.DailyGrantResult, error) {
	now = s.nowMilli(now)
	grantDate := utcDateString(now)

	var out api.DailyGrantResult
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.DailyGrantResult{GrantDate: grantDate}
		walletsCol, colErr := s.colPrimary(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.colPrimary(colCoinLedger)
		if colErr != nil {
			return colErr
		}

		var existing coinWalletDoc
		findErr := walletsCol.FindOne(txCtx, bson.M{"_id": accountID}).Decode(&existing)
		switch {
		case findErr == nil:
			if existing.LastDailyGrantDate == grantDate {
				out.Granted = false
				out.Amount = 0
				out.Balance = existing.Balance
				return nil
			}
			var updated coinWalletDoc
			setFields := bson.M{
				"lastDailyGrantDate": grantDate,
				"updatedAt":          now,
			}
			if uid > 0 {
				setFields["uid"] = uid
			}
			upErr := walletsCol.FindOneAndUpdate(
				txCtx,
				bson.M{
					"_id":                accountID,
					"lastDailyGrantDate": bson.M{"$ne": grantDate},
				},
				bson.M{
					"$inc": bson.M{
						"balance":     api.DailyGrantCoins,
						"totalEarned": api.DailyGrantCoins,
					},
					"$set": setFields,
				},
				options.FindOneAndUpdate().SetReturnDocument(options.After),
			).Decode(&updated)
			if errors.Is(upErr, mongo.ErrNoDocuments) {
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

		case errors.Is(findErr, mongo.ErrNoDocuments):
			newDoc := coinWalletDoc{
				ID:                 accountID,
				AccountID:          accountID,
				UID:                uid,
				Balance:            api.DailyGrantCoins,
				TotalEarned:        api.DailyGrantCoins,
				LastDailyGrantDate: grantDate,
				UpdatedAt:          now,
			}
			if _, insErr := walletsCol.InsertOne(txCtx, newDoc); insErr != nil {
				return insErr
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
		_, insErr := ledgerCol.InsertOne(txCtx, coinLedgerDoc{
			EntryID:      entryID,
			AccountID:    accountID,
			UID:          uid,
			Kind:         api.LedgerKindDailyGrant,
			Delta:        api.DailyGrantCoins,
			BalanceAfter: out.Balance,
			Reason:       "daily_grant:" + grantDate,
			CreatedAt:    now,
		})
		return insErr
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
	acct, found, err := s.Accounts.ByUID(ctx, in.TargetUID)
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
		walletsCol, colErr := s.colPrimary(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.colPrimary(colCoinLedger)
		if colErr != nil {
			return colErr
		}
		var updated coinWalletDoc
		upErr := walletsCol.FindOneAndUpdate(
			txCtx,
			bson.M{"_id": acct.AccountID},
			bson.M{
				"$setOnInsert": bson.M{
					"accountId":            acct.AccountID,
					"totalSpent":           int64(0),
					"creatorExp":           int64(0),
					"creatorRevenueWeight": int64(0),
					"lastDailyGrantDate":   "",
				},
				"$inc": bson.M{
					"balance":     in.Amount,
					"totalEarned": in.Amount,
				},
				"$set": bson.M{
					"uid":       acct.UID,
					"updatedAt": now,
				},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&updated)
		if upErr != nil {
			return upErr
		}
		entryID, idErr := entropy.UUIDv7At(nil, time.UnixMilli(now))
		if idErr != nil {
			return idErr
		}
		if _, insErr := ledgerCol.InsertOne(txCtx, coinLedgerDoc{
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

func (s *ReactionStore) creditCreatorMetrics(ctx context.Context, walletsCol *mongo.Collection, ownerAccountID string, ownerUID, amount, now int64) (expAdded, weightAdded int64, err error) {
	if ownerAccountID == "" || amount <= 0 {
		return 0, 0, nil
	}
	expAdded = amount * api.CreatorExpPerCoin
	weightAdded = amount * api.RevenueWeightPerCoin
	setFields := bson.M{"updatedAt": now}
	setOnInsert := bson.M{
		"accountId":          ownerAccountID,
		"balance":            int64(0),
		"totalEarned":        int64(0),
		"totalSpent":         int64(0),
		"lastDailyGrantDate": "",
	}
	if ownerUID > 0 {
		setFields["uid"] = ownerUID
	} else {
		setOnInsert["uid"] = int64(0)
	}
	_, err = walletsCol.UpdateOne(
		ctx,
		bson.M{"_id": ownerAccountID},
		bson.M{
			"$setOnInsert": setOnInsert,
			"$inc": bson.M{
				"creatorExp":           expAdded,
				"creatorRevenueWeight": weightAdded,
			},
			"$set": setFields,
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return 0, 0, err
	}
	return expAdded, weightAdded, nil
}

func (s *ReactionStore) incrementCoinCounter(ctx context.Context, countsCol *mongo.Collection, targetType, targetID string, amount, now int64) error {
	_, err := countsCol.UpdateOne(
		ctx,
		bson.M{"_id": countDocID(targetType, targetID)},
		bson.M{
			"$setOnInsert": bson.M{
				"targetType":     targetType,
				"targetId":       targetID,
				"likeCount":      int64(0),
				"totalReactions": int64(0),
				"counts":         bson.M{},
			},
			"$inc": bson.M{"coinCount": amount},
			"$set": bson.M{"updatedAt": now},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

// TipCoins atomically verifies coin cap & balance, debits the giver, records the gift and ledger,
// increments target coinCount, and credits creator EXP & revenue weight inside one MongoDB transaction.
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

		walletsCol, colErr := s.colPrimary(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		giftsCol, colErr := s.colPrimary(colCoinGifts)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.colPrimary(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.colPrimary(colCoinLedger)
		if colErr != nil {
			return colErr
		}

		// 1. Check current cumulative gift amount for this (target, giver).
		var existingGift coinGiftDoc
		giftErr := giftsCol.FindOne(txCtx, bson.M{
			"targetType": target.Type,
			"targetId":   target.ID,
			"accountId":  in.ActorAccountID,
		}).Decode(&existingGift)
		hasGift := false
		switch {
		case giftErr == nil:
			hasGift = true
			if existingGift.Amount+in.Amount > api.MaxCoinsPerTarget {
				return api.ErrCoinLimitReached
			}
		case errors.Is(giftErr, mongo.ErrNoDocuments):
			hasGift = false
		default:
			return giftErr
		}

		// 2. Atomically verify balance >= amount and debit wallet (acquires per-user document lock).
		var updatedWallet coinWalletDoc
		walletSet := bson.M{"updatedAt": now}
		if in.ActorUID > 0 {
			walletSet["uid"] = in.ActorUID
		}
		debitErr := walletsCol.FindOneAndUpdate(
			txCtx,
			bson.M{
				"_id":     in.ActorAccountID,
				"balance": bson.M{"$gte": in.Amount},
			},
			bson.M{
				"$inc": bson.M{
					"balance":    -in.Amount,
					"totalSpent": in.Amount,
				},
				"$set": walletSet,
			},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updatedWallet)
		if errors.Is(debitErr, mongo.ErrNoDocuments) {
			return api.ErrInsufficientCoins
		}
		if debitErr != nil {
			return debitErr
		}
		newBalance = updatedWallet.Balance

		// 3. Persist per-target cumulative gift under cap guard.
		if hasGift {
			giftSet := bson.M{"lastCoinedAt": now}
			if target.OwnerAccountID != "" && existingGift.RecipientAccountID == "" {
				giftSet["recipientAccountId"] = target.OwnerAccountID
				giftSet["recipientUid"] = target.OwnerUID
			}
			res, upErr := giftsCol.UpdateOne(
				txCtx,
				bson.M{
					"targetType": target.Type,
					"targetId":   target.ID,
					"accountId":  in.ActorAccountID,
					"amount":     bson.M{"$lte": api.MaxCoinsPerTarget - in.Amount},
				},
				bson.M{
					"$inc": bson.M{"amount": in.Amount},
					"$set": giftSet,
				},
			)
			if upErr != nil {
				return upErr
			}
			if res.MatchedCount == 0 {
				return api.ErrCoinLimitReached
			}
			totalGiven = existingGift.Amount + in.Amount
		} else {
			if _, insErr := giftsCol.InsertOne(txCtx, coinGiftDoc{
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
		_, insErr := ledgerCol.InsertOne(txCtx, coinLedgerDoc{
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
		return insErr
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
