// Package geoip provides a vendor-neutral offline IP geolocation lookup adapter.
package geoip

import (
	"context"
	"errors"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	geoipcontract "github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/geoip/internal/mmdb"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = mmdb.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return mmdb.Load(ctx, s)
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return mmdb.SchemaSpec()
}

type Inputs struct {
	Units      spi.UnitSink
	Settings   Settings
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func Bind(in Inputs) (lookup geoipcontract.Lookup, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(mmdb.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "geoip.lookup"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	reader := mmdb.New(in.Settings.MMDBPath).WithRuntimeCfg(in.RuntimeCfg)
	if in.Units != nil {
		unit := host.Unit{
			ID: "integrations.geoip.lookup",
			Init: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
				callCtx, finish, err := dependency.Begin(ctx, gate)
				if err != nil {
					return err
				}
				openErr := reader.Open(callCtx)
				finish(openErr != nil)
				if openErr != nil {
					return openErr
				}
				if err := res.Defer("geoip database", func(context.Context) error {
					return reader.Close()
				}); err != nil {
					return errors.Join(err, reader.Close())
				}
				return nil
			},
		}
		if err := in.Units.Add(unit); err != nil {
			return nil, err
		}
	}
	return reader, nil
}
