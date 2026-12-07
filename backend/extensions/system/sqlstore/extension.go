// Package sqlstore owns multi-instance relational storage pools (SQLite and PostgreSQL)
// routed through storage.topology@1 with per-extension connection & transaction isolation.
package sqlstore

import (
	"errors"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/sqlstore/internal/pool"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Connection = sqlconn.Connection
type Preparation = sqlconn.Preparation
type Setups = pool.SetupCollection

func NewSetups() *Setups { return pool.NewSetupCollection() }

type PoolInputs struct {
	Units    spi.UnitSink
	Topology storageport.Router
	Setups   *Setups
	Probes   storageport.ProbeSink
}

type PoolOutputs struct {
	Connection func(spi.ConsumerScope) (Connection, error)
	Transactor func(spi.ConsumerScope) (transaction.Transactor, error)
}

func RegisterPool(in PoolInputs) (result PoolOutputs, err error) {
	if in.Topology == nil || in.Setups == nil || in.Units == nil {
		return result, errors.New("missing sqlstore pool dependencies")
	}
	reg := pool.NewRegistry(in.Topology, in.Setups)
	if in.Probes != nil {
		if err := in.Probes.AddProbe(storageport.ReadinessProbe{
			ID:      "sqlstore",
			StoreID: "sqlstore-registry",
			Kind:    storageport.KindRelational,
			Check:   reg.Probe,
		}); err != nil {
			return result, err
		}
	}
	if err := in.Units.Add(host.Unit{
		ID:   "system.sqlstore.pool",
		Init: reg.Init,
	}); err != nil {
		return result, err
	}
	return PoolOutputs{
		Connection: reg.BindConnection,
		Transactor: reg.BindTransactor,
	}, nil
}
