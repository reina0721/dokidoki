// Package searchindex provides a vendor-neutral federated search index adapter.
package searchindex

import (
	"context"
	"errors"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/searchindex/internal/engine"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = engine.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return engine.Load(ctx, s)
}

type Inputs struct {
	Units         spi.UnitSink
	Settings      Settings
	Client        *http.Client
	Gates         dependency.Factory
	Topology      storage.Router
	Probers       storage.ProberSink
	SlotReporters storage.SlotReporterSink
}

func Bind(in Inputs) (client search.IndexClient, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "search.index"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	mgr := engine.NewManager(in.Settings, in.Client, gate, in.Topology)
	if in.Probers != nil {
		for _, prober := range engine.Probers(in.Client) {
			if err := in.Probers.AddProber(prober); err != nil {
				return nil, err
			}
		}
	}
	if in.SlotReporters != nil {
		if err := in.SlotReporters.AddSlotReporter(storage.SlotStatusReporter{
			ID:     "searchindex",
			Report: mgr.SlotStatuses,
		}); err != nil {
			return nil, err
		}
	}
	if in.Units != nil {
		unit := host.Unit{
			ID: "integrations.searchindex.client",
			Init: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
				if err := mgr.Open(ctx); err != nil {
					return err
				}
				if err := res.Defer("search index manager", func(closeCtx context.Context) error {
					return mgr.Close(closeCtx)
				}); err != nil {
					return errors.Join(err, mgr.Close(ctx))
				}
				return nil
			},
			Quiesce: mgr.Quiesce,
		}
		if err := in.Units.Add(unit); err != nil {
			return nil, err
		}
	}
	return mgr, nil
}
