// Package realname provides a vendor-neutral real-name identity verification adapter.
package realname

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	realnamecontract "github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	realnameimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/realname/internal/provider"
)

type Settings = realnameimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return realnameimpl.Load(ctx, s)
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return realnameimpl.SchemaSpec()
}

type Inputs struct {
	Settings   Settings
	Client     *http.Client
	Gates      dependency.Factory
	Clock      clock.Source
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func Bind(in Inputs) (provider realnamecontract.Provider, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(realnameimpl.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "realname.verify"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return realnameimpl.New(in.Settings, in.Client, in.Clock, gate).WithRuntimeCfg(in.RuntimeCfg), nil
}
