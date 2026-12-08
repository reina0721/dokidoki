// Package ratestore provides a vendor-neutral cross-replica rate-limit store adapter.
package ratestore

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	storeimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/ratestore/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// ErrDisabled signals that no remote rate-limit backend is configured.
var ErrDisabled = storeimpl.ErrDisabled

type Settings = storeimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return storeimpl.Load(ctx, s)
}

type Inputs struct {
	Units         spi.UnitSink
	Settings      Settings
	Gates         dependency.Factory
	Topology      storage.Router
	SlotReporters storage.SlotReporterSink
}

func Bind(in Inputs) (store admission.DistributedStore, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "admission.store"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	st := storeimpl.NewWithTopology(in.Settings, gate, in.Topology)
	if in.SlotReporters != nil {
		if err := in.SlotReporters.AddSlotReporter(storage.SlotStatusReporter{
			ID:     "ratestore",
			Report: st.SlotStatuses,
		}); err != nil {
			return nil, err
		}
	}
	if in.Units != nil {
		unit := host.Unit{
			ID: "integrations.ratestore.store",
			Init: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
				if err := st.Open(ctx); err != nil {
					return err
				}
				if err := res.Defer("distributed rate store", func(context.Context) error {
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
