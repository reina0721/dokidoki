package store

import (
	"context"
	"errors"
	"io"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
)

// PATStore implements api.Store on collection personal-access-tokens.
type PATStore struct {
	DS     datastore.Store
	Random io.Reader
}

func (s *PATStore) col() datastore.Collection {
	return s.DS.Collection(colPersonalAccessTokens)
}

func (s *PATStore) newID() (string, error) {
	return entropy.UUIDv7(s.Random)
}

func (s *PATStore) CreateToken(ctx context.Context, in api.CreateTokenInput) (api.TokenRecord, error) {
	if s.DS == nil {
		return api.TokenRecord{}, errors.New("pat store database unavailable")
	}
	if in.MaxActive > 0 {
		activeFilter := datastore.And(
			datastore.Eq("accountId", in.AccountID),
			datastore.Eq("revokedAt", nil),
			datastore.Gt("expiresAt", in.Now),
		)
		cnt, err := s.col().Count(ctx, activeFilter)
		if err != nil {
			return api.TokenRecord{}, err
		}
		if int(cnt) >= in.MaxActive {
			return api.TokenRecord{}, api.ErrLimitReached
		}
	}

	tokenID, err := s.newID()
	if err != nil {
		return api.TokenRecord{}, err
	}
	doc := patDoc{
		TokenID:     tokenID,
		AccountID:   in.AccountID,
		UID:         in.UID,
		Name:        in.Name,
		TokenPrefix: in.TokenPrefix,
		TokenHash:   in.TokenHash,
		Scopes:      slices.Clone(in.Scopes),
		ExpiresAt:   in.ExpiresAt,
		CreatedAt:   in.Now,
	}
	if err := s.col().InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.TokenRecord{}, api.ErrDuplicate
		}
		return api.TokenRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *PATStore) ListByAccount(ctx context.Context, accountID string) ([]api.TokenRecord, error) {
	if s.DS == nil {
		return nil, errors.New("pat store database unavailable")
	}
	var rows []patDoc
	if err := s.col().Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.TokenRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *PATStore) FindByHash(ctx context.Context, tokenHash string) (api.TokenRecord, bool, error) {
	if s.DS == nil {
		return api.TokenRecord{}, false, errors.New("pat store database unavailable")
	}
	if tokenHash == "" {
		return api.TokenRecord{}, false, nil
	}
	var doc patDoc
	err := s.col().FindOne(ctx, datastore.Eq("tokenHash", tokenHash), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.TokenRecord{}, false, nil
	}
	if err != nil {
		return api.TokenRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *PATStore) RevokeToken(ctx context.Context, accountID, tokenID string, now int64) (api.TokenRecord, error) {
	if s.DS == nil {
		return api.TokenRecord{}, errors.New("pat store database unavailable")
	}
	var doc patDoc
	err := s.col().FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("tokenId", tokenID), datastore.Eq("accountId", accountID)),
		datastore.NewMutation().Set("revokedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.TokenRecord{}, api.ErrNotFound
	}
	if err != nil {
		return api.TokenRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *PATStore) RevokeAllForAccount(ctx context.Context, accountID string, now int64) error {
	if s.DS == nil {
		return errors.New("pat store database unavailable")
	}
	if accountID == "" {
		return nil
	}
	_, err := s.col().UpdateMany(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("revokedAt", nil)),
		datastore.NewMutation().Set("revokedAt", now),
	)
	return err
}

func (s *PATStore) BatchUpdateLastUsed(ctx context.Context, updates map[string]int64) error {
	if s.DS == nil || len(updates) == 0 {
		return nil
	}
	ops := make([]datastore.BulkOp, 0, len(updates))
	for tokenID, ts := range updates {
		if tokenID == "" || ts <= 0 {
			continue
		}
		ops = append(ops, datastore.BulkOp{
			Kind:     datastore.BulkUpdateOne,
			Filter:   datastore.Eq("tokenId", tokenID),
			Mutation: datastore.NewMutation().Max("lastUsedAt", ts),
		})
	}
	if len(ops) == 0 {
		return nil
	}
	_, err := s.col().BulkWrite(ctx, ops, false)
	return err
}

func (s *PATStore) ExportAccountData(ctx context.Context, accountID string) ([]api.TokenRecord, error) {
	return s.ListByAccount(ctx, accountID)
}

func (s *PATStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if s.DS == nil {
		return errors.New("pat store database unavailable")
	}
	_, err := s.col().DeleteMany(ctx, datastore.Eq("accountId", accountID))
	return err
}
