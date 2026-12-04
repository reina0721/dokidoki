// Package database owns the selected database pool, transaction boundary and write readiness.
package database

import (
	"context"
	"errors"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/api"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/internal/pool"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/internal/setup"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Connection = dbconn.Connection
type Preparation = dbconn.Preparation

type Setups struct{ collection setup.Collection }

func NewSetups() *Setups                           { return &Setups{} }
func (s *Setups) AddSetup(item Preparation) error  { return s.collection.AddSetup(item) }
func (s *Setups) Identity(item Preparation) string { return item.ID }

func Load(ctx context.Context, section configport.Section) (api.Config, error) {
	return api.Parse(ctx, section)
}

type PoolInputs struct {
	Units    spi.UnitSink
	Settings api.Config
	Setups   *Setups
	Observer telemetry.Observer
}

type PoolOutputs struct {
	Connection Connection
	Transactor transaction.Transactor
}

func RegisterPool(in PoolInputs) (result PoolOutputs, err error) {
	if in.Setups == nil || in.Units == nil {
		return result, errors.New("missing database pool dependencies")
	}
	p := pool.NewObserved(pool.Config(in.Settings), &in.Setups.collection, in.Observer)
	budget, err := p.InitBudget()
	if err != nil {
		return result, err
	}
	if err := in.Units.Add(host.Unit{ID: "system.database.pool", InitBudget: budget, Init: p.Init}); err != nil {
		return result, err
	}
	return PoolOutputs{Connection: dbconn.New(p.Database), Transactor: p}, nil
}

// RegisterWriteReadiness resolves the current publication at probe time.
func RegisterWriteReadiness(connection Connection) (check func(context.Context) error, err error) {
	if connection == nil {
		return nil, errors.New("missing database connection")
	}
	return pool.PrimaryProbe(connection), nil
}
