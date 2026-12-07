package store

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// CoinTransferInput structurally matches growth.coins@1.0.0 without cross-leaf imports.
type CoinTransferInput = struct {
	AccountID      string
	Counterparty   string
	Amount         int64
	Reason         string
	RefKind        string
	RefID          string
	IdempotencyKey string
	Now            int64
}

// CoinTransferResult structurally matches growth.coins@1.0.0 without cross-leaf imports.
type CoinTransferResult = struct {
	EntryID      string
	TxID         string
	BalanceAfter int64
	Idempotent   bool
}

// CoinBalance structurally matches growth.coins@1.0.0 without cross-leaf imports.
type CoinBalance = struct {
	AccountID     string
	Balance       int64
	TotalCredited int64
	TotalDebited  int64
	Version       int64
	UpdatedAt     int64
}

// CoinLedger structurally matches growth.coins@1.0.0.
type CoinLedger interface {
	Credit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	Debit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	GetBalance(ctx context.Context, accountID string) (CoinBalance, error)
}

// Dependencies collects optional sibling and platform capabilities for OperationsStore.
type Dependencies struct {
	Coins      CoinLedger
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
}

// OperationsStore implements api.Store backed by MongoDB collections owned by domains.operations.
type OperationsStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	Coins      CoinLedger
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
}

// New constructs an OperationsStore wired to the selected database pool and dependencies.
func New(conn docconn.Connection, tx transaction.Transactor, deps Dependencies) *OperationsStore {
	return &OperationsStore{
		DB:         conn,
		Tx:         tx,
		Coins:      deps.Coins,
		RuntimeCfg: deps.RuntimeCfg,
		Clock:      deps.Clock,
	}
}

func (s *OperationsStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, api.ErrStorageUnavailable
	}
	return db, nil
}

func (s *OperationsStore) colPrimary(name string) (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection(name, options.Collection().SetReadPreference(readpref.Primary())), nil
}

func (s *OperationsStore) colRead(name string) (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection(name, options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *OperationsStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *OperationsStore) nowMilli(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *OperationsStore) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, s.RuntimeCfg)
}

func newID(now int64) (string, error) {
	return entropy.UUIDv7At(nil, time.UnixMilli(now))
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

func utcDayStartMillis(now int64) int64 {
	t := time.UnixMilli(now).UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).UnixMilli()
}
