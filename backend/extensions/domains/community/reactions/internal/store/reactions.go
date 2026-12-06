package store

import (
	"context"
	"errors"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type cachedCounts struct {
	LikeCount      int64
	TotalReactions int64
	Counts         map[string]int64
	CoinCount      int64
}

func cleanPositiveCounts(raw map[string]int64) map[string]int64 {
	out := make(map[string]int64, len(raw))
	for k, v := range raw {
		if v > 0 && api.ValidReactionKey(k) {
			out[k] = v
		}
	}
	return out
}

func cloneCachedCounts(c cachedCounts) cachedCounts {
	return cachedCounts{
		LikeCount:      c.LikeCount,
		TotalReactions: c.TotalReactions,
		Counts:         cleanPositiveCounts(c.Counts),
		CoinCount:      c.CoinCount,
	}
}

func (s *ReactionStore) loadCountsFromDB(ctx context.Context, targetType, targetID string, primary bool) (cachedCounts, error) {
	var col *mongo.Collection
	var err error
	if primary {
		col, err = s.colPrimary(colReactionCounts)
	} else {
		col, err = s.colRead(colReactionCounts)
	}
	if err != nil {
		return cachedCounts{}, err
	}
	var doc reactionCountDoc
	err = col.FindOne(ctx, bson.M{"_id": countDocID(targetType, targetID)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return cachedCounts{Counts: map[string]int64{}}, nil
	}
	if err != nil {
		return cachedCounts{}, err
	}
	return cachedCounts{
		LikeCount:      max(int64(0), doc.LikeCount),
		TotalReactions: max(int64(0), doc.TotalReactions),
		Counts:         cleanPositiveCounts(doc.Counts),
		CoinCount:      max(int64(0), doc.CoinCount),
	}, nil
}

func (s *ReactionStore) loadViewerState(ctx context.Context, targetType, targetID, viewerAccountID string, primary bool) ([]string, int64, error) {
	if viewerAccountID == "" {
		return []string{}, 0, nil
	}
	var reactionsCol, giftsCol *mongo.Collection
	var err error
	if primary {
		reactionsCol, err = s.colPrimary(colReactions)
		if err == nil {
			giftsCol, err = s.colPrimary(colCoinGifts)
		}
	} else {
		reactionsCol, err = s.colRead(colReactions)
		if err == nil {
			giftsCol, err = s.colRead(colCoinGifts)
		}
	}
	if err != nil {
		return nil, 0, err
	}
	cur, err := reactionsCol.Find(
		ctx,
		bson.M{"targetType": targetType, "targetId": targetID, "accountId": viewerAccountID},
		options.Find().SetProjection(bson.M{"reactionKey": 1}),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded viewer reaction keys.
		_ = cur.Close(ctx)
	}()
	keys := []string{}
	for cur.Next(ctx) {
		var row struct {
			ReactionKey string `bson:"reactionKey"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, 0, err
		}
		if row.ReactionKey != "" {
			keys = append(keys, row.ReactionKey)
		}
	}
	if err := cur.Err(); err != nil {
		return nil, 0, err
	}
	slices.Sort(keys)

	var gift struct {
		Amount int64 `bson:"amount"`
	}
	var viewerCoins int64
	err = giftsCol.FindOne(
		ctx,
		bson.M{"targetType": targetType, "targetId": targetID, "accountId": viewerAccountID},
		options.FindOne().SetProjection(bson.M{"amount": 1}),
	).Decode(&gift)
	if err == nil {
		viewerCoins = gift.Amount
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, 0, err
	}
	return keys, viewerCoins, nil
}

func (s *ReactionStore) buildSummary(ctx context.Context, targetType, targetID, viewerAccountID string, primary bool) (api.ReactionSummary, error) {
	var counts cachedCounts
	var err error
	if primary {
		counts, err = s.loadCountsFromDB(ctx, targetType, targetID, true)
	} else {
		counts, err = hotcache.GetOrLoad(ctx, s.summaryCache, countDocID(targetType, targetID), func(loadCtx context.Context) (cachedCounts, error) {
			return s.loadCountsFromDB(loadCtx, targetType, targetID, false)
		})
		if err == nil {
			counts = cloneCachedCounts(counts)
		}
	}
	if err != nil {
		return api.ReactionSummary{}, err
	}
	viewerKeys, viewerCoins, err := s.loadViewerState(ctx, targetType, targetID, viewerAccountID, primary)
	if err != nil {
		return api.ReactionSummary{}, err
	}
	return api.ReactionSummary{
		TargetType:      targetType,
		TargetID:        targetID,
		LikeCount:       counts.LikeCount,
		TotalReactions:  counts.TotalReactions,
		Counts:          counts.Counts,
		CoinCount:       counts.CoinCount,
		ViewerReactions: viewerKeys,
		ViewerLiked:     slices.Contains(viewerKeys, api.ReactionLike),
		ViewerCoins:     viewerCoins,
	}, nil
}

// GetSummary returns pre-aggregated counts and current viewer's selected reactions and coin count.
func (s *ReactionStore) GetSummary(ctx context.Context, targetType, targetRef, viewerAccountID string) (api.ReactionSummary, error) {
	target, err := s.resolveTarget(ctx, targetType, targetRef, viewerAccountID)
	if err != nil {
		return api.ReactionSummary{}, err
	}
	return s.buildSummary(ctx, target.Type, target.ID, viewerAccountID, false)
}

func (s *ReactionStore) incrementReactionCounter(ctx context.Context, countsCol *mongo.Collection, targetType, targetID, reactionKey string, now int64) error {
	incDoc := bson.M{
		"counts." + reactionKey: int64(1),
		"totalReactions":        int64(1),
	}
	if reactionKey == api.ReactionLike {
		incDoc["likeCount"] = int64(1)
	}
	setOnInsert := bson.M{
		"targetType": targetType,
		"targetId":   targetID,
		"coinCount":  int64(0),
	}
	if reactionKey != api.ReactionLike {
		setOnInsert["likeCount"] = int64(0)
	}
	_, err := countsCol.UpdateOne(
		ctx,
		bson.M{"_id": countDocID(targetType, targetID)},
		bson.M{
			"$setOnInsert": setOnInsert,
			"$inc":         incDoc,
			"$set":         bson.M{"updatedAt": now},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (s *ReactionStore) decrementReactionCounter(ctx context.Context, countsCol *mongo.Collection, targetType, targetID, reactionKey string, delta, now int64) error {
	if delta <= 0 {
		return nil
	}
	fieldPath := "counts." + reactionKey
	setDoc := bson.M{
		fieldPath: bson.M{"$max": bson.A{
			int64(0),
			bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$" + fieldPath, int64(0)}}, -delta}},
		}},
		"totalReactions": bson.M{"$max": bson.A{
			int64(0),
			bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$totalReactions", int64(0)}}, -delta}},
		}},
		"updatedAt": now,
	}
	if reactionKey == api.ReactionLike {
		setDoc["likeCount"] = bson.M{"$max": bson.A{
			int64(0),
			bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$likeCount", int64(0)}}, -delta}},
		}}
	}
	_, err := countsCol.UpdateOne(
		ctx,
		bson.M{"_id": countDocID(targetType, targetID)},
		bson.A{bson.M{"$set": setDoc}},
	)
	return err
}

// AddReaction idempotently records a user's reaction key and increments pre-aggregated counters atomically.
func (s *ReactionStore) AddReaction(ctx context.Context, in api.ReactionMutationInput) (api.ReactionMutationResult, error) {
	key, err := normalizeReactionKey(in.ReactionKey)
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	target, err := s.resolveTarget(ctx, in.TargetType, in.TargetRef, in.ActorAccountID)
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	if err := s.checkBlocked(ctx, in.ActorAccountID, target.OwnerAccountID, target.OwnerUID); err != nil {
		return api.ReactionMutationResult{}, err
	}
	now := s.nowMilli(in.Now)

	var changed bool
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		changed = false
		reactionsCol, colErr := s.colPrimary(colReactions)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.colPrimary(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		res, upErr := reactionsCol.UpdateOne(
			txCtx,
			bson.M{
				"targetType":  target.Type,
				"targetId":    target.ID,
				"accountId":   in.ActorAccountID,
				"reactionKey": key,
			},
			bson.M{
				"$setOnInsert": reactionDoc{
					TargetType:  target.Type,
					TargetID:    target.ID,
					AccountID:   in.ActorAccountID,
					UID:         in.ActorUID,
					ReactionKey: key,
					CreatedAt:   now,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if upErr != nil {
			return upErr
		}
		if res.UpsertedCount > 0 {
			changed = true
			if incErr := s.incrementReactionCounter(txCtx, countsCol, target.Type, target.ID, key, now); incErr != nil {
				return incErr
			}
		}
		return nil
	})
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	if changed {
		s.invalidateSummary(target.Type, target.ID)
	}
	summary, err := s.buildSummary(ctx, target.Type, target.ID, in.ActorAccountID, true)
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	return api.ReactionMutationResult{Changed: changed, Summary: summary}, nil
}

// RemoveReaction idempotently deletes a user's reaction key and decrements counters non-negatively.
func (s *ReactionStore) RemoveReaction(ctx context.Context, in api.ReactionMutationInput) (api.ReactionMutationResult, error) {
	key, err := normalizeReactionKey(in.ReactionKey)
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	target, err := s.resolveTarget(ctx, in.TargetType, in.TargetRef, in.ActorAccountID)
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	now := s.nowMilli(in.Now)

	var changed bool
	err = s.withTx(ctx, func(txCtx context.Context) error {
		changed = false
		reactionsCol, colErr := s.colPrimary(colReactions)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.colPrimary(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		res, delErr := reactionsCol.DeleteOne(txCtx, bson.M{
			"targetType":  target.Type,
			"targetId":    target.ID,
			"accountId":   in.ActorAccountID,
			"reactionKey": key,
		})
		if delErr != nil {
			return delErr
		}
		if res.DeletedCount > 0 {
			changed = true
			if decErr := s.decrementReactionCounter(txCtx, countsCol, target.Type, target.ID, key, res.DeletedCount, now); decErr != nil {
				return decErr
			}
		}
		return nil
	})
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	if changed {
		s.invalidateSummary(target.Type, target.ID)
	}
	summary, err := s.buildSummary(ctx, target.Type, target.ID, in.ActorAccountID, true)
	if err != nil {
		return api.ReactionMutationResult{}, err
	}
	return api.ReactionMutationResult{Changed: changed, Summary: summary}, nil
}
