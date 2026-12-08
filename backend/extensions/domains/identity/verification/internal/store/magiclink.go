package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type magicLinkDoc struct {
	TokenHash      string     `store:"tokenHash"`
	AccountID      string     `store:"accountId,omitempty"`
	EmailLowerCase string     `store:"emailLowerCase"`
	CreatedAt      time.Time  `store:"createdAt"`
	ExpiresAt      time.Time  `store:"expiresAt"`
	UsedAt         *time.Time `store:"usedAt,omitempty"`
}

type MagicLinkStore struct {
	store datastore.Store
}

func NewMagicLinkStore(st datastore.Store) *MagicLinkStore {
	return &MagicLinkStore{store: st}
}

func (s *MagicLinkStore) collection() datastore.Collection {
	return s.store.Collection("magic-login-tokens")
}

func (s *MagicLinkStore) InsertMagicLink(ctx context.Context, record api.MagicLinkTokenRecord) error {
	doc := magicLinkDoc{
		TokenHash:      record.TokenHash,
		AccountID:      record.AccountID,
		EmailLowerCase: record.EmailLowerCase,
		CreatedAt:      record.CreatedAt.UTC(),
		ExpiresAt:      record.ExpiresAt.UTC(),
	}
	return s.collection().InsertOne(ctx, doc)
}

func (s *MagicLinkStore) DeleteUnusedMagicLink(ctx context.Context, tokenHash string) error {
	_, err := s.collection().DeleteOne(ctx, datastore.And(datastore.Eq("tokenHash", tokenHash), datastore.Eq("usedAt", nil)))
	return err
}

func (s *MagicLinkStore) ConsumeMagicLink(ctx context.Context, tokenHash string, now time.Time) (api.MagicLinkResult, bool, error) {
	var doc magicLinkDoc
	nowUTC := now.UTC()
	err := s.collection().FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("tokenHash", tokenHash),
			datastore.Eq("usedAt", nil),
			datastore.Gt("expiresAt", nowUTC),
		),
		datastore.NewMutation().Set("usedAt", nowUTC),
		datastore.FindOneAndUpdateOptions{ReturnAfter: false},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.MagicLinkResult{}, false, nil
	}
	if err != nil {
		return api.MagicLinkResult{}, false, err
	}
	return api.MagicLinkResult{
		AccountID:      doc.AccountID,
		EmailLowerCase: doc.EmailLowerCase,
	}, true, nil
}
