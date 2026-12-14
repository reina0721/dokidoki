// Package hotcache provides an instance-local bounded L1 cache and singleflight
// factory integrated with host shutdown, observability metrics, and live runtime
// budget governance ("system.cache.policy").
package hotcache

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	cacheport "github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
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

type FactoryInputs struct {
	Units    spi.UnitSink
	Settings Settings
	Clock    clock.Source
	Observer telemetry.Observer
}

type FactoryOutputs struct {
	Factory cacheport.Factory
	Applier PolicyApplier
}

func BindFactory(in FactoryInputs) (result FactoryOutputs, err error) {
	f := store.NewFactory(in.Settings, in.Clock, in.Observer)
	if in.Units != nil {
		if err := in.Units.Add(host.Unit{
			ID: "system.hotcache.factory",
			Init: func(_ context.Context, resources host.ResourceScope, _ host.TaskScope) error {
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
