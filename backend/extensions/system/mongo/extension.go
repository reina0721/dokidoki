// Package mongo registers the system-owned MongoDB pool and its readiness contribution.
package mongo

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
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
	p := pool.New(pool.Config(cfg), &setups.collection)
	if err := probes.AddProbe(transport.Probe{ID: "mongo.primary", Check: p.Probe}); err != nil {
		return nil, nil, err
	}
	if err := out.Add(host.Unit{ID: "system.mongo.pool", InitBudget: p.InitBudget(), Init: p.Init}); err != nil {
		return nil, nil, err
	}
	return p, p, nil
}
