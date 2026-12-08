package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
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
	walletsCol, err := s.col(colCoinWallets)
	if err != nil {
		return nil, err
	}
	reactionsCol, err := s.col(colReactions)
	if err != nil {
		return nil, err
	}
	giftsCol, err := s.col(colCoinGifts)
	if err != nil {
		return nil, err
	}
	ledgerCol, err := s.col(colCoinLedger)
	if err != nil {
		return nil, err
	}

	payload := exportedAccountPayload{
		Reactions:  []exportedReaction{},
		CoinGifts:  []exportedCoinGift{},
		CoinLedger: []exportedLedgerEntry{},
	}

	var wDoc coinWalletDoc
	wErr := walletsCol.FindOne(ctx, datastore.Eq("_id", accountID), datastore.FindOneOptions{}, &wDoc)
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
	} else if !errors.Is(wErr, datastore.ErrNotFound) {
		return nil, wErr
	}

	var reactionDocs []reactionDoc
	if err := reactionsCol.Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&reactionDocs,
	); err != nil {
		return nil, err
	}
	for _, d := range reactionDocs {
		payload.Reactions = append(payload.Reactions, exportedReaction{
			TargetType:  d.TargetType,
			TargetID:    d.TargetID,
			ReactionKey: d.ReactionKey,
			CreatedAt:   d.CreatedAt,
		})
	}

	var giftDocs []coinGiftDoc
	if err := giftsCol.Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("lastCoinedAt")}},
		&giftDocs,
	); err != nil {
		return nil, err
	}
	for _, d := range giftDocs {
		payload.CoinGifts = append(payload.CoinGifts, exportedCoinGift{
			TargetType:    d.TargetType,
			TargetID:      d.TargetID,
			RecipientUID:  d.RecipientUID,
			Amount:        d.Amount,
			FirstCoinedAt: d.FirstCoinedAt,
			LastCoinedAt:  d.LastCoinedAt,
		})
	}

	var ledgerDocs []coinLedgerDoc
	if err := ledgerCol.Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&ledgerDocs,
	); err != nil {
		return nil, err
	}
	for _, d := range ledgerDocs {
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
		reactionsCol, colErr := s.col(colReactions)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.col(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		walletsCol, colErr := s.col(colCoinWallets)
		if colErr != nil {
			return colErr
		}
		giftsCol, colErr := s.col(colCoinGifts)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.col(colCoinLedger)
		if colErr != nil {
			return colErr
		}

		var rows []struct {
			TargetType  string `store:"targetType"`
			TargetID    string `store:"targetId"`
			ReactionKey string `store:"reactionKey"`
		}
		if findErr := reactionsCol.Find(
			txCtx,
			datastore.Eq("accountId", accountID),
			datastore.FindOptions{Projection: []string{"targetType", "targetId", "reactionKey"}},
			&rows,
		); findErr != nil {
			return findErr
		}
		deltas := map[targetReactionTuple]int64{}
		for _, row := range rows {
			key := targetReactionTuple{targetType: row.TargetType, targetID: row.TargetID, reactionKey: row.ReactionKey}
			deltas[key]++
		}

		if len(deltas) > 0 {
			if _, delErr := reactionsCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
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

		if _, delErr := walletsCol.DeleteOne(txCtx, datastore.Eq("_id", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := giftsCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := ledgerCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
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
