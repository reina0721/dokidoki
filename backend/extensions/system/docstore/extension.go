// Package docstore owns multi-instance document storage pools routed through
// storage.topology@1 with per-extension connection & transaction isolation.
package docstore

import (
	"errors"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/pool"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/setup"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Connection = docconn.Connection
type Preparation = docconn.Preparation

type Setups struct{ collection setup.Collection }

func NewSetups() *Setups                                                   { return &Setups{} }
func (s *Setups) AddSetup(item Preparation) error                          { return s.collection.AddSetup(item) }
func (s *Setups) AddScopedSetup(scope spi.ConsumerScope, item Preparation) error {
	return s.collection.AddScopedSetup(scope, item)
}
func (s *Setups) Identity(item Preparation) string { return item.ID }

type PoolInputs struct {
	Units    spi.UnitSink
	Topology storageport.Router
	Setups   *Setups
	Probes   storageport.ProbeSink
	Observer telemetry.Observer
}

type PoolOutputs struct {
	Connection func(spi.ConsumerScope) (Connection, error)
	Transactor func(spi.ConsumerScope) (transaction.Transactor, error)
}

func RegisterPool(in PoolInputs) (result PoolOutputs, err error) {
	if in.Topology == nil || in.Setups == nil || in.Units == nil {
		return result, errors.New("missing docstore pool dependencies")
	}
	reg := pool.NewRegistry(in.Topology, &in.Setups.collection, in.Observer)
	if in.Probes != nil {
		if err := in.Probes.AddProbe(storageport.ReadinessProbe{
			ID:      "docstore",
			StoreID: "docstore-registry",
			Kind:    storageport.KindDocument,
			Check:   reg.Probe,
		}); err != nil {
			return result, err
		}
	}
	budget, err := reg.InitBudget()
	if err != nil {
		return result, err
	}
	if err := in.Units.Add(host.Unit{ID: "system.docstore.pool", InitBudget: budget, Init: reg.Init}); err != nil {
		return result, err
	}
	return PoolOutputs{
		Connection: reg.BindConnection,
		Transactor: reg.BindTransactor,
	}, nil
}
