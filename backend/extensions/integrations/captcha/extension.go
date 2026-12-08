// Package captcha provides a vendor-neutral human-verification challenge adapter.
package captcha

import (
	"context"
	"net/http"

	captchacontract "github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	verifierimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/captcha/internal/verifier"
)

type Settings = verifierimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return verifierimpl.Load(ctx, s)
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return verifierimpl.SchemaSpec()
}

type Inputs struct {
	Settings   Settings
	Client     *http.Client
	Clock      clock.Source
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func Bind(in Inputs) (verifier captchacontract.Verifier, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(verifierimpl.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "captcha.verify"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return verifierimpl.New(in.Settings, in.Client, in.Clock).WithGate(gate).WithRuntimeCfg(in.RuntimeCfg), nil
}
