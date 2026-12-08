package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
)

const (
	accountHydrationCacheName    = "pats-account-hydration"
	accountHydrationCacheEntries = 2048
	accountHydrationCacheTTL     = 30 * time.Second
)

type hydratedAccount struct {
	UID            int64
	LifecycleState string
}

// PATStore implements api.Store on collection personal-access-tokens.
type PATStore struct {
	DS        datastore.Store
	Accounts  api.AccountDirectory
	Lifecycle api.AccountLifecycle
	Clock     clock.Source
	Random    io.Reader

	accountCache hotcache.Namespace
}

// NewPATStore initializes a PATStore and optionally attaches a bounded L1 hydration cache.
func NewPATStore(ds datastore.Store, cacheFactory hotcache.Factory, accounts api.AccountDirectory, lifecycle api.AccountLifecycle, clk clock.Source, rng io.Reader) (*PATStore, error) {
	st := &PATStore{
		DS:        ds,
		Accounts:  accounts,
		Lifecycle: lifecycle,
		Clock:     clk,
		Random:    rng,
	}
	if cacheFactory != nil {
		ns, err := cacheFactory.Namespace(hotcache.Spec{
			Name:       accountHydrationCacheName,
			MaxEntries: accountHydrationCacheEntries,
			DefaultTTL: accountHydrationCacheTTL,
		})
		if err != nil {
			return nil, err
		}
		st.accountCache = ns
	}
	return st, nil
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
	rec := doc.toAPI()
	if h, ok := s.hydrateAccount(ctx, rec.AccountID); ok {
		if h.UID > 0 {
			rec.UID = h.UID
		}
		if h.LifecycleState != "" {
			rec.LifecycleState = h.LifecycleState
		}
	}
	return rec, true, nil
}

func (s *PATStore) hydrateAccount(ctx context.Context, accountID string) (hydratedAccount, bool) {
	if accountID == "" || (s.Accounts == nil && s.Lifecycle == nil) {
		return hydratedAccount{}, false
	}
	loaded, err := hotcache.GetOrLoad(ctx, s.accountCache, accountID, func(loadCtx context.Context) (hydratedAccount, error) {
		var out hydratedAccount
		if s.Accounts != nil {
			if acct, ok, err := s.Accounts.ByAccountID(loadCtx, accountID); err == nil && ok {
				out.UID = acct.UID
			}
		}
		if s.Lifecycle != nil {
			if lc, ok, err := s.Lifecycle.GetLifecycle(loadCtx, accountID); err == nil && ok {
				out.LifecycleState = lc.State
			}
		}
		return out, nil
	})
	if err != nil {
		return hydratedAccount{}, false
	}
	return loaded, true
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

func (s *PATStore) CleanupAccountData(ctx context.Context, accountID string) ([]string, error) {
	if s.DS == nil {
		return nil, errors.New("pat store database unavailable")
	}
	if s.accountCache != nil {
		s.accountCache.Delete(accountID)
	}
	existing, err := s.ListByAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, 0, len(existing))
	for _, rec := range existing {
		if rec.TokenHash != "" {
			hashes = append(hashes, rec.TokenHash)
		}
	}
	if _, err := s.col().DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return nil, err
	}
	return hashes, nil
}
