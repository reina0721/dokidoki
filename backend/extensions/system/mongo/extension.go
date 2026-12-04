// Package mongo registers the system-owned MongoDB pool and optional readiness check.
package mongo

import (
	"context"
	"errors"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/api"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/pool"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/setup"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Setups struct{ collection setup.Collection }

func NewSetups() *Setups { return &Setups{} }

func (s *Setups) AddSetup(item api.Setup) error { return s.collection.AddSetup(setup.Entry(item)) }

func (s *Setups) Identity(item api.Setup) string { return item.ID }

func Load(ctx context.Context, section configport.Section) (api.Config, error) {
	return api.Parse(ctx, section)
}

type PoolInputs struct {
	Sources  telemetry.Sources
	Units    spi.UnitSink
	Settings api.Config
	Setups   *Setups
	Observer telemetry.Observer
}

type PoolOutputs struct {
	Database   api.Database
	Transactor transaction.Transactor
	Boundary   transaction.Boundary
}

func RegisterPool(in PoolInputs) (result PoolOutputs, err error) {
	telemetry.SelectSource(in.Sources, "system.mongo.pool")
	p := pool.NewObserved(pool.Config(in.Settings), &in.Setups.collection, in.Observer)
	budget, err := p.InitBudget()
	if err != nil {
		return result, err
	}
	if err = in.Units.Add(host.Unit{ID: "system.mongo.pool", InitBudget: budget, Init: p.Init}); err != nil {
		return result, err
	}
	return PoolOutputs{Database: p, Transactor: p, Boundary: p}, nil
}

// RegisterWriteReadiness binds the selected writer without acquiring a handle.
// Each call checks the primary currently owned by the running pool.
func RegisterWriteReadiness(database api.Database) (check func(context.Context) error, err error) {
	if database == nil {
		return nil, errors.New("missing MongoDB database provider")
	}
	return func(ctx context.Context) error {
		return pool.CheckPrimary(ctx, database.Database())
	}, nil
}
