// Package hotcache provides an instance-local bounded L1 cache and singleflight
// factory integrated with host shutdown, observability metrics, and live runtime
// budget governance ("system.cache.policy").
package hotcache

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	cacheport "github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/hotcache/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = store.Settings
type PolicyApplier = func(quota.CachePolicy)

func LoadSettings(ctx context.Context, section configport.Section) (Settings, error) {
	return store.LoadSettings(ctx, section)
}

// WakeupBrokerEntry carries an optional cross-process cache invalidation broker contribution.
type WakeupBrokerEntry = struct {
	ID     string
	Broker realtime.Broker
}

// WakeupBrokers collects an optional cross-process invalidation broker.
type WakeupBrokers struct {
	broker realtime.Broker
}

// NewWakeupBrokers constructs a passive 0..1 broker receiver.
func NewWakeupBrokers() *WakeupBrokers {
	return &WakeupBrokers{}
}

// WakeupBrokerID returns the submission identity of item.
func (w *WakeupBrokers) WakeupBrokerID(item WakeupBrokerEntry) string {
	return item.ID
}

// AddWakeupBroker registers the cross-process invalidation broker.
func (w *WakeupBrokers) AddWakeupBroker(item WakeupBrokerEntry) error {
	if item.Broker == nil {
		return errors.New("hotcache wakeup broker is required")
	}
	w.broker = item.Broker
	return nil
}

type FactoryInputs struct {
	Units         spi.UnitSink
	Settings      Settings
	Clock         clock.Source
	Observer      telemetry.Observer
	WakeupBrokers *WakeupBrokers
	Topology      storage.Router
}

type FactoryOutputs struct {
	Factory cacheport.Factory
	Applier PolicyApplier
}

func BindFactory(in FactoryInputs) (result FactoryOutputs, err error) {
	f := store.NewFactory(in.Settings, in.Clock, in.Observer)
	var broker realtime.Broker
	if in.WakeupBrokers != nil {
		broker = in.WakeupBrokers.broker
	}
	if in.Units != nil {
		if err := in.Units.Add(host.Unit{
			ID: "system.hotcache.factory",
			Init: func(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
				if broker != nil {
					if err := f.SetBroker(ctx, broker); err != nil {
						return err
					}
				}
				if in.Topology != nil {
					f.WatchTopology(in.Topology)
				}
				return resources.Defer("hotcache", f.Close)
			},
			Quiesce: f.Close,
		}); err != nil {
			return FactoryOutputs{}, err
		}
	}
	return FactoryOutputs{
		Factory: f,
		Applier: f.ApplyPolicy,
	}, nil
}

type PolicyInputs struct {
	Units      spi.UnitSink
	Applier    PolicyApplier
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func RegisterPolicy(in PolicyInputs) error {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(quota.CachePolicySchemaSpec()); err != nil {
			return err
		}
	}
	if in.Units != nil && in.Applier != nil && in.RuntimeCfg != nil {
		if err := in.Units.Add(host.Unit{
			ID: "system.hotcache.policy",
			Init: func(_ context.Context, res host.ResourceScope, _ host.TaskScope) error {
				get, unsub := quota.BindCachePolicy(in.RuntimeCfg, in.Applier)
				in.Applier(get())
				return res.Defer("hotcache-policy-watch", func(context.Context) error {
					unsub()
					return nil
				})
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
