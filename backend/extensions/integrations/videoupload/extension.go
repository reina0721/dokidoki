package videoupload

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := client.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "VIDEO_UPLOAD_DEPENDENCY_POLICY", "DEPENDENCY_CFSTREAM_POLICY")
	}
	return cfg, err
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (reservations api.Reservations, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.upload"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return client.NewWithGate(in.Settings, in.Client, gate), nil
}
