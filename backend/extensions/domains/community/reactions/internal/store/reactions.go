package store

import (
	"context"
	"errors"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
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

func (s *ReactionStore) loadCountsFromDB(ctx context.Context, targetType, targetID string) (cachedCounts, error) {
	col, err := s.col(colReactionCounts)
	if err != nil {
		return cachedCounts{}, err
	}
	var doc reactionCountDoc
	err = col.FindOne(ctx, datastore.Eq("_id", countDocID(targetType, targetID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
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

func (s *ReactionStore) loadViewerState(ctx context.Context, targetType, targetID, viewerAccountID string) ([]string, int64, error) {
	if viewerAccountID == "" {
		return []string{}, 0, nil
	}
	reactionsCol, err := s.col(colReactions)
	if err != nil {
		return nil, 0, err
	}
	giftsCol, err := s.col(colCoinGifts)
	if err != nil {
		return nil, 0, err
	}
	var rows []struct {
		ReactionKey string `store:"reactionKey"`
	}
	err = reactionsCol.Find(
		ctx,
		datastore.And(
			datastore.Eq("targetType", targetType),
			datastore.Eq("targetId", targetID),
			datastore.Eq("accountId", viewerAccountID),
		),
		datastore.FindOptions{Projection: []string{"reactionKey"}},
		&rows,
	)
	if err != nil {
		return nil, 0, err
	}
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.ReactionKey != "" {
			keys = append(keys, row.ReactionKey)
		}
	}
	slices.Sort(keys)

	var gift struct {
		Amount int64 `store:"amount"`
	}
	var viewerCoins int64
	err = giftsCol.FindOne(
		ctx,
		datastore.And(
			datastore.Eq("targetType", targetType),
			datastore.Eq("targetId", targetID),
			datastore.Eq("accountId", viewerAccountID),
		),
		datastore.FindOneOptions{Projection: []string{"amount"}},
		&gift,
	)
	if err == nil {
		viewerCoins = gift.Amount
	} else if !errors.Is(err, datastore.ErrNotFound) {
		return nil, 0, err
	}
	return keys, viewerCoins, nil
}

func (s *ReactionStore) buildSummary(ctx context.Context, targetType, targetID, viewerAccountID string, bypassCache bool) (api.ReactionSummary, error) {
	var counts cachedCounts
	var err error
	if bypassCache {
		counts, err = s.loadCountsFromDB(ctx, targetType, targetID)
	} else {
		counts, err = hotcache.GetOrLoad(ctx, s.summaryCache, countDocID(targetType, targetID), func(loadCtx context.Context) (cachedCounts, error) {
			return s.loadCountsFromDB(loadCtx, targetType, targetID)
		})
		if err == nil {
			counts = cloneCachedCounts(counts)
		}
	}
	if err != nil {
		return api.ReactionSummary{}, err
	}
	viewerKeys, viewerCoins, err := s.loadViewerState(ctx, targetType, targetID, viewerAccountID)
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

func (s *ReactionStore) incrementReactionCounter(ctx context.Context, countsCol datastore.Collection, targetType, targetID, reactionKey string, now int64) error {
	mut := datastore.NewMutation().
		SetOnInsert("targetType", targetType).
		SetOnInsert("targetId", targetID).
		SetOnInsert("coinCount", int64(0)).
		Inc("counts."+reactionKey, int64(1)).
		Inc("totalReactions", int64(1)).
		Set("updatedAt", now)
	if reactionKey == api.ReactionLike {
		mut = mut.Inc("likeCount", int64(1))
	} else {
		mut = mut.SetOnInsert("likeCount", int64(0))
	}
	_, err := countsCol.UpdateOne(ctx, datastore.Eq("_id", countDocID(targetType, targetID)), mut, true)
	return err
}

func (s *ReactionStore) decrementReactionCounter(ctx context.Context, countsCol datastore.Collection, targetType, targetID, reactionKey string, delta, now int64) error {
	if delta <= 0 {
		return nil
	}
	var doc reactionCountDoc
	err := countsCol.FindOne(ctx, datastore.Eq("_id", countDocID(targetType, targetID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var curKey int64
	if doc.Counts != nil {
		curKey = doc.Counts[reactionKey]
	}
	mut := datastore.NewMutation().
		Set("counts."+reactionKey, max(int64(0), curKey-delta)).
		Set("totalReactions", max(int64(0), doc.TotalReactions-delta)).
		Set("updatedAt", now)
	if reactionKey == api.ReactionLike {
		mut = mut.Set("likeCount", max(int64(0), doc.LikeCount-delta))
	}
	_, err = countsCol.UpdateOne(ctx, datastore.Eq("_id", countDocID(targetType, targetID)), mut, false)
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
		reactionsCol, colErr := s.col(colReactions)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.col(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		res, upErr := reactionsCol.UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("targetType", target.Type),
				datastore.Eq("targetId", target.ID),
				datastore.Eq("accountId", in.ActorAccountID),
				datastore.Eq("reactionKey", key),
			),
			datastore.NewMutation().
				SetOnInsert("uid", in.ActorUID).
				SetOnInsert("createdAt", now),
			true,
		)
		if upErr != nil {
			return upErr
		}
		if res.Upserted > 0 {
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
		reactionsCol, colErr := s.col(colReactions)
		if colErr != nil {
			return colErr
		}
		countsCol, colErr := s.col(colReactionCounts)
		if colErr != nil {
			return colErr
		}
		deleted, delErr := reactionsCol.DeleteOne(txCtx, datastore.And(
			datastore.Eq("targetType", target.Type),
			datastore.Eq("targetId", target.ID),
			datastore.Eq("accountId", in.ActorAccountID),
			datastore.Eq("reactionKey", key),
		))
		if delErr != nil {
			return delErr
		}
		if deleted > 0 {
			changed = true
			if decErr := s.decrementReactionCounter(txCtx, countsCol, target.Type, target.ID, key, deleted, now); decErr != nil {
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
