// Package mediaproc provides vendor-neutral media probing, adaptive transcoding, sprite generation, and image processing.
package mediaproc

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	procimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/processor"
)

type Settings = procimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return procimpl.Load(ctx, s)
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return procimpl.SchemaSpec()
}

type Inputs struct {
	Settings   Settings
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func Bind(in Inputs) (processor mediaprocport.Processor, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(procimpl.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "mediaproc.process"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return procimpl.NewWithGate(in.Settings, gate).WithRuntimeCfg(in.RuntimeCfg), nil
}
