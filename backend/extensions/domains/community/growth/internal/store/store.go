package store

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	levelCacheName       = "growth-level"
	levelCacheTTL        = 30 * time.Second
	levelCacheMaxEntries = 16384

	medalCacheName       = "growth-equipped-medal"
	medalCacheTTL        = 30 * time.Second
	medalCacheMaxEntries = 16384

	maxTxDupRetries = 4
)

// AccountSummary structurally matches accounts.directory@1.0.0 without cross-leaf imports.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.0.0.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// Dependencies collects optional sibling and platform capabilities for GrowthStore.
type Dependencies struct {
	Accounts   AccountDirectory
	RuntimeCfg runtimecfg.Reader
	HotCache   hotcache.Factory
	Clock      clock.Source
}

// GrowthStore implements api.Store backed by private collections owned by domains.growth.
type GrowthStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	Accounts   AccountDirectory
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	levelCache hotcache.Namespace
	medalCache hotcache.Namespace
}

// New constructs a GrowthStore and initializes its optional bounded hotcache namespaces.
func New(conn docconn.Connection, tx transaction.Transactor, deps Dependencies) (*GrowthStore, error) {
	var levelNS, medalNS hotcache.Namespace
	if deps.HotCache != nil {
		var err error
		levelNS, err = deps.HotCache.Namespace(hotcache.Spec{
			Name:       levelCacheName,
			MaxEntries: levelCacheMaxEntries,
			DefaultTTL: levelCacheTTL,
		})
		if err != nil {
			return nil, err
		}
		medalNS, err = deps.HotCache.Namespace(hotcache.Spec{
			Name:       medalCacheName,
			MaxEntries: medalCacheMaxEntries,
			DefaultTTL: medalCacheTTL,
		})
		if err != nil {
			return nil, err
		}
	}
	return &GrowthStore{
		DB:         conn,
		Tx:         tx,
		Accounts:   deps.Accounts,
		RuntimeCfg: deps.RuntimeCfg,
		Clock:      deps.Clock,
		levelCache: levelNS,
		medalCache: medalNS,
	}, nil
}

func (s *GrowthStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, api.ErrStorageUnavailable
	}
	return db, nil
}

func (s *GrowthStore) colPrimary(name string) (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection(name, options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *GrowthStore) colRead(name string) (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection(name, options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *GrowthStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *GrowthStore) withTxRetry(ctx context.Context, fn func(context.Context) error) error {
	var err error
	for range maxTxDupRetries {
		err = s.withTx(ctx, fn)
		if err == nil || !mongo.IsDuplicateKeyError(err) {
			return err
		}
	}
	return err
}

func (s *GrowthStore) nowMilli(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *GrowthStore) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, s.RuntimeCfg)
}

func newID(now int64) (string, error) {
	return entropy.UUIDv7At(nil, time.UnixMilli(now))
}

func (s *GrowthStore) invalidateLevel(accountID string) {
	if s.levelCache != nil && accountID != "" {
		s.levelCache.Delete(accountID)
	}
}

func (s *GrowthStore) invalidateMedal(accountID string) {
	if s.medalCache != nil && accountID != "" {
		s.medalCache.Delete(accountID)
	}
}

func normalizePagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}
