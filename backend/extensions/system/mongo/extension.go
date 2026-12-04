// Package mongo registers the system-owned MongoDB pool and optional readiness check.
package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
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

func Register(out spi.UnitSink, cfg api.Config, probes transport.Probes, setups *Setups) (api.Database, transaction.Transactor, error) {
	return Bind(out, cfg, probes, setups, nil)
}

func Bind(out spi.UnitSink, cfg api.Config, probes transport.Probes, setups *Setups, observer telemetry.Observer) (api.Database, transaction.Transactor, error) {
	// Existing embedded bindings submit their probe before acquiring the host unit.
	return bindPool(out, cfg, setups, observer, func(db api.Database) error {
		check, err := RegisterWriteReadiness(db)
		if err != nil {
			return err
		}
		return probes.AddProbe(transport.Probe{ID: "mongo.primary", Check: check})
	})
}

type PoolInputs struct {
	Units    spi.UnitSink
	Settings api.Config
	Setups   *Setups
	Observer telemetry.Observer
}

type PoolOutputs struct {
	Connection dbconn.Connection
	Database   api.Database
	Transactor transaction.Transactor
}

func RegisterPool(in PoolInputs) (result PoolOutputs, err error) {
	db, tx, err := bindPool(in.Units, in.Settings, in.Setups, in.Observer, nil)
	if err != nil {
		return PoolOutputs{}, err
	}
	return PoolOutputs{Database: db, Connection: dbconn.New(db.Database), Transactor: tx}, nil
}

func bindPool(out spi.UnitSink, cfg api.Config, setups *Setups, observer telemetry.Observer, before func(api.Database) error) (api.Database, transaction.Transactor, error) {
	p := pool.NewObserved(pool.Config(cfg), &setups.collection, observer)
	budget, err := p.InitBudget()
	if err != nil {
		return nil, nil, err
	}
	if before != nil {
		if err := before(p); err != nil {
			return nil, nil, err
		}
	}
	if err := out.Add(host.Unit{ID: "system.mongo.pool", InitBudget: budget, Init: p.Init}); err != nil {
		return nil, nil, err
	}
	return p, p, nil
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
