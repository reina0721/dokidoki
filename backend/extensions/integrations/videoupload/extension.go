package videoupload

import (
	"context"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload/internal/cloudflare"
	"net/http"
)

type Settings = cloudflare.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := cloudflare.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "VIDEO_UPLOAD_DEPENDENCY_POLICY", "DEPENDENCY_CFSTREAM_POLICY")
	}
	return cfg, err
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
	Sources  telemetry.Sources
}

func Bind(in Inputs) (result media.ResumableUpload, err error) {
	telemetry.SelectSource(in.Sources, "integrations.video-upload.reserve")
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.upload"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return cloudflare.NewWithGate(in.Settings, in.Client, gate), nil
}
