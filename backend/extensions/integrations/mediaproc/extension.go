// Package mediaproc provides vendor-neutral media probing, adaptive transcoding, sprite generation, and image processing.
package mediaproc

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	procimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/processor"
)

type Settings = procimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return procimpl.Load(ctx, s)
}

type Inputs struct {
	Settings Settings
	Gates    dependency.Factory
}

func Bind(in Inputs) (processor mediaprocport.Processor, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "mediaproc.process"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return procimpl.NewWithGate(in.Settings, gate), nil
}
