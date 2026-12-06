package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *GrowthStore) loadCoinAccount(ctx context.Context, col *mongo.Collection, accountID string) (coinAccountDoc, bool, error) {
	var doc coinAccountDoc
	err := col.FindOne(ctx, bson.M{"_id": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return coinAccountDoc{ID: accountID, AccountID: accountID}, false, nil
	}
	if err != nil {
		return coinAccountDoc{}, false, err
	}
	return doc, true, nil
}

// creditCoinsInTx atomically credits a user's unified virtual coin account and
// writes an immutable double-entry row to growth-coin-journal inside txCtx.
func (s *GrowthStore) creditCoinsInTx(txCtx context.Context, in api.CoinTransferInput) (api.CoinTransferResult, error) {
	accountID := strings.TrimSpace(in.AccountID)
	if accountID == "" {
		return api.CoinTransferResult{}, api.ErrInvalidInput
	}
	if in.Amount <= 0 {
		return api.CoinTransferResult{}, api.ErrInvalidCoinAmount
	}
	reason := api.NormalizeSlug(in.Reason)
	if !api.ValidCoinReason(reason) {
		return api.CoinTransferResult{}, api.ErrInvalidCoinReason
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if utf8.RuneCountInString(idemKey) > 128 {
		return api.CoinTransferResult{}, api.ErrInvalidIdempotencyKey
	}

	acctCol, err := s.colPrimary(colCoinAccounts)
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	journalCol, err := s.colPrimary(colCoinJournal)
	if err != nil {
		return api.CoinTransferResult{}, err
	}

	if idemKey != "" {
		var existing coinJournalDoc
		findErr := journalCol.FindOne(txCtx, bson.M{"idempotencyKey": idemKey}).Decode(&existing)
		if findErr == nil {
			return api.CoinTransferResult{
				EntryID:      existing.EntryID,
				TxID:         existing.TxID,
				BalanceAfter: existing.BalanceAfter,
				Idempotent:   true,
			}, nil
		}
		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return api.CoinTransferResult{}, findErr
		}
	}

	now := s.nowMilli(in.Now)
	var updated coinAccountDoc
	upErr := acctCol.FindOneAndUpdate(
		txCtx,
		bson.M{"_id": accountID},
		bson.M{
			"$setOnInsert": bson.M{
				"accountId":    accountID,
				"totalDebited": int64(0),
			},
			"$inc": bson.M{
				"balance":       in.Amount,
				"totalCredited": in.Amount,
				"version":       int64(1),
			},
			"$set": bson.M{"updatedAt": now},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&updated)
	if upErr != nil {
		return api.CoinTransferResult{}, upErr
	}

	entryID, err := newID(now)
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	txID, err := newID(now)
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	debitAcct := strings.TrimSpace(in.Counterparty)
	if debitAcct == "" {
		debitAcct = api.SystemTreasuryAcct
	}
	doc := coinJournalDoc{
		EntryID:        entryID,
		TxID:           txID,
		DebitAccount:   debitAcct,
		CreditAccount:  accountID,
		AccountID:      accountID,
		Direction:      api.CoinDirectionCredit,
		Amount:         in.Amount,
		Reason:         reason,
		RefKind:        strings.TrimSpace(in.RefKind),
		RefID:          strings.TrimSpace(in.RefID),
		BalanceAfter:   updated.Balance,
		IdempotencyKey: idemKey,
		CreatedAt:      now,
	}
	if _, insErr := journalCol.InsertOne(txCtx, doc); insErr != nil {
		return api.CoinTransferResult{}, insErr
	}
	return api.CoinTransferResult{
		EntryID:      entryID,
		TxID:         txID,
		BalanceAfter: updated.Balance,
		Idempotent:   false,
	}, nil
}

// debitCoinsInTx atomically verifies balance >= amount with conditional filter
// {accountId, balance: {$gte: amount}}, debits the account, and appends an
// immutable double-entry row to growth-coin-journal inside txCtx.
func (s *GrowthStore) debitCoinsInTx(txCtx context.Context, in api.CoinTransferInput) (api.CoinTransferResult, error) {
	accountID := strings.TrimSpace(in.AccountID)
	if accountID == "" {
		return api.CoinTransferResult{}, api.ErrInvalidInput
	}
	if in.Amount <= 0 {
		return api.CoinTransferResult{}, api.ErrInvalidCoinAmount
	}
	reason := api.NormalizeSlug(in.Reason)
	if !api.ValidCoinReason(reason) {
		return api.CoinTransferResult{}, api.ErrInvalidCoinReason
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if utf8.RuneCountInString(idemKey) > 128 {
		return api.CoinTransferResult{}, api.ErrInvalidIdempotencyKey
	}

	acctCol, err := s.colPrimary(colCoinAccounts)
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	journalCol, err := s.colPrimary(colCoinJournal)
	if err != nil {
		return api.CoinTransferResult{}, err
	}

	if idemKey != "" {
		var existing coinJournalDoc
		findErr := journalCol.FindOne(txCtx, bson.M{"idempotencyKey": idemKey}).Decode(&existing)
		if findErr == nil {
			return api.CoinTransferResult{
				EntryID:      existing.EntryID,
				TxID:         existing.TxID,
				BalanceAfter: existing.BalanceAfter,
				Idempotent:   true,
			}, nil
		}
		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return api.CoinTransferResult{}, findErr
		}
	}

	now := s.nowMilli(in.Now)
	var updated coinAccountDoc
	upErr := acctCol.FindOneAndUpdate(
		txCtx,
		bson.M{
			"_id":       accountID,
			"accountId": accountID,
			"balance":   bson.M{"$gte": in.Amount},
		},
		bson.M{
			"$inc": bson.M{
				"balance":      -in.Amount,
				"totalDebited": in.Amount,
				"version":      int64(1),
			},
			"$set": bson.M{"updatedAt": now},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(upErr, mongo.ErrNoDocuments) {
		return api.CoinTransferResult{}, api.ErrInsufficientCoins
	}
	if upErr != nil {
		return api.CoinTransferResult{}, upErr
	}

	entryID, err := newID(now)
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	txID, err := newID(now)
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	creditAcct := strings.TrimSpace(in.Counterparty)
	if creditAcct == "" {
		creditAcct = api.SystemBurnAcct
	}
	doc := coinJournalDoc{
		EntryID:        entryID,
		TxID:           txID,
		DebitAccount:   accountID,
		CreditAccount:  creditAcct,
		AccountID:      accountID,
		Direction:      api.CoinDirectionDebit,
		Amount:         in.Amount,
		Reason:         reason,
		RefKind:        strings.TrimSpace(in.RefKind),
		RefID:          strings.TrimSpace(in.RefID),
		BalanceAfter:   updated.Balance,
		IdempotencyKey: idemKey,
		CreatedAt:      now,
	}
	if _, insErr := journalCol.InsertOne(txCtx, doc); insErr != nil {
		return api.CoinTransferResult{}, insErr
	}
	return api.CoinTransferResult{
		EntryID:      entryID,
		TxID:         txID,
		BalanceAfter: updated.Balance,
		Idempotent:   false,
	}, nil
}

// Credit implements growth.coins@1.Credit atomically inside a transaction.
func (s *GrowthStore) Credit(ctx context.Context, in api.CoinTransferInput) (api.CoinTransferResult, error) {
	var out api.CoinTransferResult
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		var txErr error
		out, txErr = s.creditCoinsInTx(txCtx, in)
		return txErr
	})
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	return out, nil
}

// Debit implements growth.coins@1.Debit with atomic concurrent overdraft prevention.
func (s *GrowthStore) Debit(ctx context.Context, in api.CoinTransferInput) (api.CoinTransferResult, error) {
	var out api.CoinTransferResult
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		var txErr error
		out, txErr = s.debitCoinsInTx(txCtx, in)
		return txErr
	})
	if err != nil {
		return api.CoinTransferResult{}, err
	}
	return out, nil
}

// GetBalance implements growth.coins@1.GetBalance.
func (s *GrowthStore) GetBalance(ctx context.Context, accountID string) (api.CoinBalance, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.CoinBalance{}, api.ErrInvalidInput
	}
	col, err := s.colPrimary(colCoinAccounts)
	if err != nil {
		return api.CoinBalance{}, err
	}
	doc, _, err := s.loadCoinAccount(ctx, col, accountID)
	if err != nil {
		return api.CoinBalance{}, err
	}
	return toCoinBalance(doc), nil
}

// ListCoinLedger returns the user's current coin balance and paginated double-entry journal rows.
func (s *GrowthStore) ListCoinLedger(ctx context.Context, q api.CoinLedgerQuery) (api.CoinBalance, []api.CoinJournalEntry, int64, error) {
	bal, err := s.GetBalance(ctx, q.AccountID)
	if err != nil {
		return api.CoinBalance{}, nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	journalCol, err := s.colRead(colCoinJournal)
	if err != nil {
		return api.CoinBalance{}, nil, 0, err
	}
	filter := bson.M{"accountId": q.AccountID}
	if reason := api.NormalizeSlug(q.Reason); reason != "" {
		if !api.ValidCoinReason(reason) {
			return api.CoinBalance{}, nil, 0, api.ErrInvalidCoinReason
		}
		filter["reason"] = reason
	}
	total, err := journalCol.CountDocuments(ctx, filter)
	if err != nil {
		return api.CoinBalance{}, nil, 0, err
	}
	if total == 0 {
		return bal, []api.CoinJournalEntry{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := journalCol.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "entryId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return api.CoinBalance{}, nil, 0, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded coin journal rows.
		_ = cur.Close(ctx)
	}()
	entries := make([]api.CoinJournalEntry, 0, pageSize)
	for cur.Next(ctx) {
		var d coinJournalDoc
		if decErr := cur.Decode(&d); decErr != nil {
			return api.CoinBalance{}, nil, 0, decErr
		}
		entries = append(entries, toCoinJournalEntry(d))
	}
	if err := cur.Err(); err != nil {
		return api.CoinBalance{}, nil, 0, err
	}
	return bal, entries, total, nil
}

// SpendCoins executes a self-service atomic coin debit (rename, bounty, or retroactive_card)
// with mandatory idempotency key and optional retroactive card fulfillment.
func (s *GrowthStore) SpendCoins(ctx context.Context, in api.SpendCoinsInput) (api.SpendCoinsOutcome, error) {
	reason := api.NormalizeSlug(in.Reason)
	if !api.ValidSpendReason(reason) {
		return api.SpendCoinsOutcome{}, api.ErrInvalidCoinReason
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" || utf8.RuneCountInString(idemKey) > 128 {
		return api.SpendCoinsOutcome{}, api.ErrInvalidIdempotencyKey
	}
	cfg := s.settings(ctx)
	amount := in.Amount
	switch reason {
	case api.CoinReasonRename:
		if amount <= 0 {
			amount = cfg.RenameCoinCost
		}
	case api.CoinReasonRetroactiveCard:
		if amount <= 0 {
			amount = cfg.RetroactiveCardCoinCost
		}
	case api.CoinReasonBounty:
		if amount <= 0 {
			return api.SpendCoinsOutcome{}, api.ErrInvalidCoinAmount
		}
	}
	if amount <= 0 || amount > api.MaxSpendAmount {
		return api.SpendCoinsOutcome{}, api.ErrInvalidCoinAmount
	}
	now := s.nowMilli(in.Now)
	scopedIdemKey := "spend:" + in.AccountID + ":" + idemKey

	var out api.SpendCoinsOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SpendCoinsOutcome{}
		res, debErr := s.debitCoinsInTx(txCtx, api.CoinTransferInput{
			AccountID:      in.AccountID,
			Counterparty:   api.SystemBurnAcct,
			Amount:         amount,
			Reason:         reason,
			RefKind:        strings.TrimSpace(in.RefKind),
			RefID:          strings.TrimSpace(in.RefID),
			IdempotencyKey: scopedIdemKey,
			Now:            now,
		})
		if debErr != nil {
			return debErr
		}

		var cards int64
		acctCol, colErr := s.colPrimary(colAccounts)
		if colErr != nil {
			return colErr
		}
		if reason == api.CoinReasonRetroactiveCard && !res.Idempotent {
			var updatedAcct accountDoc
			upErr := acctCol.FindOneAndUpdate(
				txCtx,
				bson.M{"_id": in.AccountID},
				bson.M{
					"$setOnInsert": bson.M{
						"accountId":          in.AccountID,
						"totalExp":           int64(0),
						"level":              0,
						"isFormalMember":     false,
						"unlockedPartitions": []string{},
					},
					"$inc": bson.M{"retroactiveCards": int64(1)},
					"$set": bson.M{"uid": in.UID, "updatedAt": now},
				},
				options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
			).Decode(&updatedAcct)
			if upErr != nil {
				return upErr
			}
			cards = updatedAcct.RetroactiveCards
		} else {
			doc, _, loadErr := s.loadAccountDoc(txCtx, acctCol, in.AccountID)
			if loadErr != nil {
				return loadErr
			}
			cards = doc.RetroactiveCards
		}

		out = api.SpendCoinsOutcome{
			EntryID:          res.EntryID,
			TxID:             res.TxID,
			Amount:           amount,
			Reason:           reason,
			BalanceAfter:     res.BalanceAfter,
			Idempotent:       res.Idempotent,
			RetroactiveCards: cards,
		}
		return nil
	})
	if err != nil {
		return api.SpendCoinsOutcome{}, err
	}
	return out, nil
}
