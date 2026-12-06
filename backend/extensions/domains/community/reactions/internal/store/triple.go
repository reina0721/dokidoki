package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Triple idempotently coordinates Like + Coin + Default Favorite Folder in one request.
// Repeated calls never double-like, never double-charge coins, and never duplicate favorites.
func (s *ReactionStore) Triple(ctx context.Context, in api.TripleInput) (api.TripleResult, error) {
	coins := in.Coins
	if coins == 0 {
		coins = api.DefaultTripleCoins
	}
	if coins < api.MinTipCoins || coins > api.MaxTipCoins {
		return api.TripleResult{}, api.ErrInvalidCoinAmount
	}
	target, err := s.resolveTarget(ctx, in.TargetType, in.TargetRef, in.ActorAccountID)
	if err != nil {
		return api.TripleResult{}, err
	}
	if err := s.checkBlocked(ctx, in.ActorAccountID, target.OwnerAccountID, target.OwnerUID); err != nil {
		return api.TripleResult{}, err
	}
	now := s.nowMilli(in.Now)

	var (
		likeAdded       bool
		coined          bool
		coinsAdded      int64
		totalCoinsGiven int64
		balance         int64
		ledgerEntryID   string
	)
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		likeAdded = false
		coined = false
		coinsAdded = 0
		totalCoinsGiven = 0
		balance = 0
		ledgerEntryID = ""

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

		// Step (a): idempotently add "like".
		res, upErr := reactionsCol.UpdateOne(
			txCtx,
			bson.M{
				"targetType":  target.Type,
				"targetId":    target.ID,
				"accountId":   in.ActorAccountID,
				"reactionKey": api.ReactionLike,
			},
			bson.M{
				"$setOnInsert": reactionDoc{
					TargetType:  target.Type,
					TargetID:    target.ID,
					AccountID:   in.ActorAccountID,
					UID:         in.ActorUID,
					ReactionKey: api.ReactionLike,
					CreatedAt:   now,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if upErr != nil {
			return upErr
		}
		if res.UpsertedCount > 0 {
			likeAdded = true
			if incErr := s.incrementReactionCounter(txCtx, countsCol, target.Type, target.ID, api.ReactionLike, now); incErr != nil {
				return incErr
			}
		}

		// Step (b): idempotently tip coins if not yet coined and not own work.
		var existingGift coinGiftDoc
		giftErr := giftsCol.FindOne(txCtx, bson.M{
			"targetType": target.Type,
			"targetId":   target.ID,
			"accountId":  in.ActorAccountID,
		}).Decode(&existingGift)
		switch {
		case giftErr == nil:
			// Already coined this target -> idempotently satisfied with zero additional debit.
			coined = true
			coinsAdded = 0
			totalCoinsGiven = existingGift.Amount
			bal, balErr := s.readWalletBalance(txCtx, walletsCol, in.ActorAccountID)
			if balErr != nil {
				return balErr
			}
			balance = bal

		case errors.Is(giftErr, mongo.ErrNoDocuments):
			if target.OwnerAccountID != "" && target.OwnerAccountID == in.ActorAccountID {
				// Authors do not tip coins to their own work; still complete like + favorite.
				coined = false
				coinsAdded = 0
				totalCoinsGiven = 0
				bal, balErr := s.readWalletBalance(txCtx, walletsCol, in.ActorAccountID)
				if balErr != nil {
					return balErr
				}
				balance = bal
				return nil
			}
			var updatedWallet coinWalletDoc
			walletSet := bson.M{"updatedAt": now}
			if in.ActorUID > 0 {
				walletSet["uid"] = in.ActorUID
			}
			debitErr := walletsCol.FindOneAndUpdate(
				txCtx,
				bson.M{
					"_id":     in.ActorAccountID,
					"balance": bson.M{"$gte": coins},
				},
				bson.M{
					"$inc": bson.M{
						"balance":    -coins,
						"totalSpent": coins,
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
			if _, insErr := giftsCol.InsertOne(txCtx, coinGiftDoc{
				AccountID:          in.ActorAccountID,
				UID:                in.ActorUID,
				TargetType:         target.Type,
				TargetID:           target.ID,
				RecipientAccountID: target.OwnerAccountID,
				RecipientUID:       target.OwnerUID,
				Amount:             coins,
				FirstCoinedAt:      now,
				LastCoinedAt:       now,
			}); insErr != nil {
				return insErr
			}
			if cntErr := s.incrementCoinCounter(txCtx, countsCol, target.Type, target.ID, coins, now); cntErr != nil {
				return cntErr
			}
			if target.OwnerAccountID != "" && target.OwnerAccountID != in.ActorAccountID {
				if _, _, credErr := s.creditCreatorMetrics(txCtx, walletsCol, target.OwnerAccountID, target.OwnerUID, coins, now); credErr != nil {
					return credErr
				}
			}
			entryID, idErr := entropy.UUIDv7At(nil, time.UnixMilli(now))
			if idErr != nil {
				return idErr
			}
			ledgerEntryID = entryID
			if _, ledErr := ledgerCol.InsertOne(txCtx, coinLedgerDoc{
				EntryID:               entryID,
				AccountID:             in.ActorAccountID,
				UID:                   in.ActorUID,
				Kind:                  api.LedgerKindTipDebit,
				Delta:                 -coins,
				BalanceAfter:          updatedWallet.Balance,
				TargetType:            target.Type,
				TargetID:              target.ID,
				CounterpartyAccountID: target.OwnerAccountID,
				CreatedAt:             now,
			}); ledErr != nil {
				return ledErr
			}
			coined = true
			coinsAdded = coins
			totalCoinsGiven = coins
			balance = updatedWallet.Balance

		default:
			return giftErr
		}
		return nil
	})
	if err != nil {
		return api.TripleResult{}, err
	}
	if coinsAdded > 0 && ledgerEntryID != "" {
		if mirrorErr := s.mirrorCoinDebit(
			ctx, in.ActorAccountID, target.OwnerAccountID, coinsAdded,
			"tip", target.Type, target.ID,
			"reactions:tip:"+ledgerEntryID, now,
		); mirrorErr != nil {
			return api.TripleResult{}, mirrorErr
		}
	}

	if likeAdded || coinsAdded > 0 {
		s.invalidateSummary(target.Type, target.ID)
	}

	// Step (c): idempotently add video to default favorite folder when wired.
	var (
		favorited     bool
		favoriteID    int64
		favoriteAdded bool
	)
	if target.Type == api.TargetTypeVideo && s.Favorites != nil {
		favID, favAdded, favErr := s.Favorites.AddVideoToDefault(ctx, in.ActorAccountID, in.ActorUID, target.VideoRef, now)
		if favErr != nil {
			return api.TripleResult{}, favErr
		}
		favorited = true
		favoriteID = favID
		favoriteAdded = favAdded
	}

	summary, err := s.buildSummary(ctx, target.Type, target.ID, in.ActorAccountID, true)
	if err != nil {
		return api.TripleResult{}, err
	}
	return api.TripleResult{
		Liked:           true,
		LikeAdded:       likeAdded,
		Coined:          coined,
		CoinsAdded:      coinsAdded,
		TotalCoinsGiven: totalCoinsGiven,
		Balance:         balance,
		Favorited:       favorited,
		FavoriteID:      favoriteID,
		FavoriteAdded:   favoriteAdded,
		Summary:         summary,
	}, nil
}
