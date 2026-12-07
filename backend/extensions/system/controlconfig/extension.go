// Package controlconfig provides the Quadrant-0 multi-engine dynamic configuration
// and feature-flag control plane isolated from business data stores.
package controlconfig

import (
	"context"
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/schemas"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/store"
)

type Settings = store.Settings
type Schemas = schemas.Collection

type WakeupBrokerEntry = struct {
	ID     string
	Broker realtime.Broker
}

type WakeupBrokers struct {
	broker realtime.Broker
}

func NewWakeupBrokers() *WakeupBrokers { return &WakeupBrokers{} }

func (w *WakeupBrokers) WakeupBrokerID(item WakeupBrokerEntry) string { return item.ID }

func (w *WakeupBrokers) AddWakeupBroker(item WakeupBrokerEntry) error {
	if item.Broker == nil {
		return errors.New("wakeup broker is required")
	}
	w.broker = item.Broker
	return nil
}

func NewSchemas() *Schemas { return schemas.NewCollection() }

func LoadSettings(ctx context.Context, section configport.Section) (Settings, error) {
	return store.ParseSettings(ctx, section)
}

type StoreInputs struct {
	Units         spi.UnitSink
	Settings      Settings
	Topology      storageport.Router
	LocalPolicy   configport.LocalKeyPolicy
	Schemas       *Schemas
	WakeupBrokers *WakeupBrokers
	Probes        storageport.ProbeSink
	HotCache      hotcache.Factory
	Clock         clock.Source
	Logger        *slog.Logger
}

type StoreOutputs struct {
	Reader runtimecfg.Reader
	Flags  runtimecfg.FlagEvaluator
	Admin  runtimecfg.AdminStore
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	if in.Topology == nil {
		return StoreOutputs{}, errors.New("system.controlconfig.store requires storage.topology@1")
	}
	ep, ok := in.Topology.ResolveRole(storageport.RoleConfig)
	if !ok {
		return StoreOutputs{}, errors.New("system.controlconfig.store requires storage.config role binding")
	}
	var broker realtime.Broker
	if in.WakeupBrokers != nil {
		broker = in.WakeupBrokers.broker
	}
	svc, err := store.NewService(store.Options{
		Endpoint:    ep,
		Schemas:     in.Schemas,
		LocalPolicy: in.LocalPolicy,
		Settings:    in.Settings,
		HotCache:    in.HotCache,
		Broker:      broker,
		Clock:       in.Clock,
		Logger:      in.Logger,
	})
	if err != nil {
		return StoreOutputs{}, err
	}
	if in.Probes != nil {
		if err := in.Probes.AddProbe(storageport.ReadinessProbe{
			ID:      "controlconfig",
			StoreID: ep.ID,
			Kind:    ep.Kind,
			Check:   svc.Ping,
		}); err != nil {
			return StoreOutputs{}, err
		}
	}
	if in.Units != nil {
		if err := in.Units.Add(svc.Unit("system.controlconfig.store")); err != nil {
			return StoreOutputs{}, err
		}
	}
	return StoreOutputs{
		Reader: svc,
		Flags:  svc,
		Admin:  svc,
	}, nil
}
