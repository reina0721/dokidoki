// Package translate provides a vendor-neutral machine translation adapter.
package translate

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	translatecontract "github.com/reina0721/dokidoki/backend/contracts/infra/translate"
	providerimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/translate/internal/provider"
)

type Settings = providerimpl.Settings
type HTTPDoer = providerimpl.HTTPDoer

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return providerimpl.Load(ctx, s)
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return providerimpl.SchemaSpec()
}

type Inputs struct {
	Settings   Settings
	SafeClient HTTPDoer
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func Bind(in Inputs) (provider translatecontract.Translator, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(providerimpl.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "translate.text"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return providerimpl.New(in.Settings, in.SafeClient, gate).WithRuntimeCfg(in.RuntimeCfg), nil
}
