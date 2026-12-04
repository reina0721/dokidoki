package imageupload

import (
	"context"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload/internal/cloudflare"
	"net/http"
)

type Settings = cloudflare.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := cloudflare.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "IMAGE_SIGNING_DEPENDENCY_POLICY", "DEPENDENCY_CFIMAGES_POLICY")
	}
	return cfg, err
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
	Sources  telemetry.Sources
}

func Bind(in Inputs) (result media.ImageIssuer, err error) {
	telemetry.SelectSource(in.Sources, "integrations.image-upload.sign")
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "image.sign"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return cloudflare.NewWithGate(in.Settings, in.Client, gate), nil
}
