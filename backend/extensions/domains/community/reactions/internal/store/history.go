package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
)

func (s *ReactionStore) hydrateWork(ctx context.Context, viewerAccountID, targetType, targetID string) *content.WorkSummary {
	if s.Works == nil {
		return nil
	}
	summary, found, err := s.Works.ResolveWork(s.detachTx(ctx), viewerAccountID, targetType, targetID)
	if err != nil || !found {
		return nil
	}
	cp := summary
	return &cp
}

func normalizeFilterTargetType(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		return "", nil
	}
	if !api.ValidTargetType(t) {
		return "", api.ErrInvalidTargetType
	}
	return t, nil
}

func (s *ReactionStore) listLikes(ctx context.Context, ownerAccountID, viewerAccountID, targetType string, page, pageSize int) ([]api.LikedWorkItem, int64, error) {
	filterType, err := normalizeFilterTargetType(targetType)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	col, err := s.col(colReactions)
	if err != nil {
		return nil, 0, err
	}
	preds := []datastore.Filter{
		datastore.Eq("accountId", ownerAccountID),
		datastore.Eq("reactionKey", api.ReactionLike),
	}
	if filterType != "" {
		preds = append(preds, datastore.Eq("targetType", filterType))
	}
	filter := datastore.And(preds...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.LikedWorkItem{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []reactionDoc
	err = col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("_id")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.LikedWorkItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.LikedWorkItem{
			TargetType: d.TargetType,
			TargetID:   d.TargetID,
			LikedAt:    d.CreatedAt,
			Work:       s.hydrateWork(ctx, viewerAccountID, d.TargetType, d.TargetID),
		})
	}
	return out, total, nil
}

func (s *ReactionStore) listCoins(ctx context.Context, ownerAccountID, viewerAccountID, targetType string, page, pageSize int) ([]api.CoinHistoryItem, int64, error) {
	filterType, err := normalizeFilterTargetType(targetType)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	col, err := s.col(colCoinGifts)
	if err != nil {
		return nil, 0, err
	}
	preds := []datastore.Filter{datastore.Eq("accountId", ownerAccountID)}
	if filterType != "" {
		preds = append(preds, datastore.Eq("targetType", filterType))
	}
	filter := datastore.And(preds...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.CoinHistoryItem{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []coinGiftDoc
	err = col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("lastCoinedAt"), datastore.Desc("_id")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.CoinHistoryItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.CoinHistoryItem{
			TargetType:         d.TargetType,
			TargetID:           d.TargetID,
			RecipientAccountID: d.RecipientAccountID,
			RecipientUID:       d.RecipientUID,
			Amount:             d.Amount,
			FirstCoinedAt:      d.FirstCoinedAt,
			LastCoinedAt:       d.LastCoinedAt,
			Work:               s.hydrateWork(ctx, viewerAccountID, d.TargetType, d.TargetID),
		})
	}
	return out, total, nil
}

// ListMyLikes returns the authenticated user's paginated liked works.
func (s *ReactionStore) ListMyLikes(ctx context.Context, q api.SelfHistoryQuery) ([]api.LikedWorkItem, int64, error) {
	return s.listLikes(ctx, q.AccountID, q.AccountID, q.TargetType, q.Page, q.PageSize)
}

// ListUserLikes returns a user's paginated liked works after enforcing privacy.likes and block rules.
func (s *ReactionStore) ListUserLikes(ctx context.Context, q api.PublicHistoryQuery) ([]api.LikedWorkItem, int64, error) {
	if s.Accounts == nil {
		return nil, 0, api.ErrAccountDirectoryUnavailable
	}
	target, found, err := s.Accounts.ByUID(s.detachTx(ctx), q.TargetUID)
	if err != nil {
		return nil, 0, err
	}
	if !found || target.AccountID == "" {
		return nil, 0, api.ErrUserNotFound
	}
	if err := s.checkHistoryAccess(ctx, target.AccountID, target.UID, q.ViewerAccountID, "likes"); err != nil {
		return nil, 0, err
	}
	return s.listLikes(ctx, target.AccountID, q.ViewerAccountID, q.TargetType, q.Page, q.PageSize)
}

// ListMyCoinHistory returns the authenticated user's paginated recent coin tips.
func (s *ReactionStore) ListMyCoinHistory(ctx context.Context, q api.SelfHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
	return s.listCoins(ctx, q.AccountID, q.AccountID, q.TargetType, q.Page, q.PageSize)
}

// ListUserCoinHistory returns a user's paginated recent coin tips after enforcing privacy.coins and block rules.
func (s *ReactionStore) ListUserCoinHistory(ctx context.Context, q api.PublicHistoryQuery) ([]api.CoinHistoryItem, int64, error) {
	if s.Accounts == nil {
		return nil, 0, api.ErrAccountDirectoryUnavailable
	}
	target, found, err := s.Accounts.ByUID(s.detachTx(ctx), q.TargetUID)
	if err != nil {
		return nil, 0, err
	}
	if !found || target.AccountID == "" {
		return nil, 0, api.ErrUserNotFound
	}
	if err := s.checkHistoryAccess(ctx, target.AccountID, target.UID, q.ViewerAccountID, "coins"); err != nil {
		return nil, 0, err
	}
	return s.listCoins(ctx, target.AccountID, q.ViewerAccountID, q.TargetType, q.Page, q.PageSize)
}
