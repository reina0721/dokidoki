package store

import (
	"context"
	"encoding/json"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type exportedWallet struct {
	Balance              int64  `json:"balance"`
	TotalEarned          int64  `json:"totalEarned"`
	TotalSpent           int64  `json:"totalSpent"`
	CreatorExp           int64  `json:"creatorExp"`
	CreatorRevenueWeight int64  `json:"creatorRevenueWeight"`
	LastDailyGrantDate   string `json:"lastDailyGrantDate,omitempty"`
	UpdatedAt            int64  `json:"updatedAt"`
}

type exportedReaction struct {
	TargetType  string `json:"targetType"`
	TargetID    string `json:"targetId"`
	ReactionKey string `json:"reactionKey"`
	CreatedAt   int64  `json:"createdAt"`
}

type exportedCoinGift struct {
	TargetType    string `json:"targetType"`
	TargetID      string `json:"targetId"`
	RecipientUID  int64  `json:"recipientUid,omitempty"`
	Amount        int64  `json:"amount"`
	FirstCoinedAt int64  `json:"firstCoinedAt"`
	LastCoinedAt  int64  `json:"lastCoinedAt"`
}

type exportedLedgerEntry struct {
	EntryID      string `json:"entryId"`
	Kind         string `json:"kind"`
	Delta        int64  `json:"delta"`
	BalanceAfter int64  `json:"balanceAfter"`
	TargetType   string `json:"targetType,omitempty"`
	TargetID     string `json:"targetId,omitempty"`
	Reason       string `json:"reason,omitempty"`
	CreatedAt    int64  `json:"createdAt"`
}

type exportedAccountPayload struct {
	Wallet     *exportedWallet       `json:"wallet,omitempty"`
	Reactions  []exportedReaction    `json:"reactions"`
	CoinGifts  []exportedCoinGift    `json:"coinGifts"`
	CoinLedger []exportedLedgerEntry `json:"coinLedger"`
}

// ExportAccountData serializes the user's reactions, wallet, coin gifts, and coin ledger for dataexport.sources@1.
func (s *ReactionStore) ExportAccountData(ctx context.Context, accountID string) ([]byte, error) {
	walletsCol, err := s.colRead(colCoinWallets)
	if err != nil {
		return nil, err
	}
	reactionsCol, err := s.colRead(colReactions)
	if err != nil {
		return nil, err
	}
	giftsCol, err := s.colRead(colCoinGifts)
	if err != nil {
		return nil, err
	}
	ledgerCol, err := s.colRead(colCoinLedger)
	if err != nil {
		return nil, err
	}

	payload := exportedAccountPayload{
		Reactions:  []exportedReaction{},
		CoinGifts:  []exportedCoinGift{},
		CoinLedger: []exportedLedgerEntry{},
	}

	var wDoc coinWalletDoc
	wErr := walletsCol.FindOne(ctx, bson.M{"_id": accountID}).Decode(&wDoc)
	if wErr == nil {
		payload.Wallet = &exportedWallet{
			Balance:              wDoc.Balance,
			TotalEarned:          wDoc.TotalEarned,
			TotalSpent:           wDoc.TotalSpent,
			CreatorExp:           wDoc.CreatorExp,
			CreatorRevenueWeight: wDoc.CreatorRevenueWeight,
			LastDailyGrantDate:   wDoc.LastDailyGrantDate,
			UpdatedAt:            wDoc.UpdatedAt,
		}
	} else if !errors.Is(wErr, mongo.ErrNoDocuments) {
		return nil, wErr
	}

	rCur, err := reactionsCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded reaction export rows.
		_ = rCur.Close(ctx)
	}()
	for rCur.Next(ctx) {
		var d reactionDoc
		if err := rCur.Decode(&d); err != nil {
			return nil, err
		}
		payload.Reactions = append(payload.Reactions, exportedReaction{
			TargetType:  d.TargetType,
			TargetID:    d.TargetID,
			ReactionKey: d.ReactionKey,
			CreatedAt:   d.CreatedAt,
		})
	}
	if err := rCur.Err(); err != nil {
		return nil, err
	}

	gCur, err := giftsCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "lastCoinedAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded coin gift export rows.
		_ = gCur.Close(ctx)
	}()
	for gCur.Next(ctx) {
		var d coinGiftDoc
		if err := gCur.Decode(&d); err != nil {
			return nil, err
		}
		payload.CoinGifts = append(payload.CoinGifts, exportedCoinGift{
			TargetType:    d.TargetType,
			TargetID:      d.TargetID,
			RecipientUID:  d.RecipientUID,
			Amount:        d.Amount,
			FirstCoinedAt: d.FirstCoinedAt,
			LastCoinedAt:  d.LastCoinedAt,
		})
	}
	if err := gCur.Err(); err != nil {
		return nil, err
	}

	lCur, err := ledgerCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded coin ledger export rows.
		_ = lCur.Close(ctx)
	}()
	for lCur.Next(ctx) {
		var d coinLedgerDoc
		if err := lCur.Decode(&d); err != nil {
			return nil, err
		}
		payload.CoinLedger = append(payload.CoinLedger, exportedLedgerEntry{
			EntryID:      d.EntryID,
			Kind:         d.Kind,
			Delta:        d.Delta,
			BalanceAfter: d.BalanceAfter,
			TargetType:   d.TargetType,
			TargetID:     d.TargetID,
			Reason:       d.Reason,
			CreatedAt:    d.CreatedAt,
		})
	}
	if err := lCur.Err(); err != nil {
		return nil, err
	}

	return json.MarshalIndent(payload, "", "  ")
}

type targetReactionTuple struct {
	targetType  string
	targetID    string
	reactionKey string
}

// AnonymizeAccount removes personal likes/reactions (decrementing counters), personal wallet,
// coin gift history, and coin ledger rows for accounts.cleanup@1 while preserving recipients' earned stats.
func (s *ReactionStore) AnonymizeAccount(ctx context.Context, accountID string) error {
	now := s.nowMilli(0)
	var affectedTargets [][2]string
	err := s.withTx(ctx, func(txCtx context.Context) error {
		affectedTargets = nil
		reactionsCol, colErr := s.colPrimary(colReactions)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.colPrimary(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		walletsCol, colErr := s.colPrimary(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		giftsCol, colErr := s.colPrimary(colCoinGifts)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.colPrimary(colCoinLedger)
		if colErr != nil {
			return colErr
		}

		cur, findErr := reactionsCol.Find(
			txCtx,
			bson.M{"accountId": accountID},
			options.Find().SetProjection(bson.M{"targetType": 1, "targetId": 1, "reactionKey": 1}),
		)
		if findErr != nil {
			return findErr
		}
		deltas := map[targetReactionTuple]int64{}
		for cur.Next(txCtx) {
			var row struct {
				TargetType  string `bson:"targetType"`
				TargetID    string `bson:"targetId"`
				ReactionKey string `bson:"reactionKey"`
			}
			if decErr := cur.Decode(&row); decErr != nil {
				// Close cursor before returning decode failure from anonymization transaction.
				_ = cur.Close(txCtx)
				return decErr
			}
			key := targetReactionTuple{targetType: row.TargetType, targetID: row.TargetID, reactionKey: row.ReactionKey}
			deltas[key]++
		}
		curErr := cur.Err()
		// Cursor fully drained; close error cannot change collected counter deltas.
		_ = cur.Close(txCtx)
		if curErr != nil {
			return curErr
		}

		if len(deltas) > 0 {
			if _, delErr := reactionsCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
				return delErr
			}
			seen := map[[2]string]bool{}
			for k, delta := range deltas {
				if decErr := s.decrementReactionCounter(txCtx, countsCol, k.targetType, k.targetID, k.reactionKey, delta, now); decErr != nil {
					return decErr
				}
				pair := [2]string{k.targetType, k.targetID}
				if !seen[pair] {
					seen[pair] = true
					affectedTargets = append(affectedTargets, pair)
				}
			}
		}

		if _, delErr := walletsCol.DeleteOne(txCtx, bson.M{"_id": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := giftsCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := ledgerCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, pair := range affectedTargets {
		s.invalidateSummary(pair[0], pair[1])
	}
	return nil
}
