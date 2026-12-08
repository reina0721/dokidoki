// Package cachestore provides a vendor-neutral cross-replica L2 cache adapter.
package cachestore

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/cache"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	storeimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/cachestore/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = storeimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return storeimpl.Load(ctx, s)
}

type Inputs struct {
	Units         spi.UnitSink
	Settings      Settings
	Gates         dependency.Factory
	Topology      storage.Router
	Probers       storage.ProberSink
	SlotReporters storage.SlotReporterSink
}

func Bind(in Inputs) (store cache.RemoteStore, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "cache.remote"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	st := storeimpl.NewWithTopology(in.Settings, gate, in.Topology)
	if in.Probers != nil {
		for _, prober := range storeimpl.Probers() {
			if err := in.Probers.AddProber(prober); err != nil {
				return nil, err
			}
		}
	}
	if in.SlotReporters != nil {
		if err := in.SlotReporters.AddSlotReporter(storage.SlotStatusReporter{
			ID:     "cachestore",
			Report: st.SlotStatuses,
		}); err != nil {
			return nil, err
		}
	}
	if in.Units != nil {
		unit := host.Unit{
			ID: "integrations.cachestore.remote",
			Init: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
				if err := st.Open(ctx); err != nil {
					return err
				}
				if err := res.Defer("remote cache store", func(context.Context) error {
					return st.Close()
				}); err != nil {
					return errors.Join(err, st.Close())
				}
				return nil
			},
			Quiesce: st.Quiesce,
		}
		if err := in.Units.Add(unit); err != nil {
			return nil, err
		}
	}
	return st, nil
}
