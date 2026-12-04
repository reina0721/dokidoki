package imageupload

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/imageupload/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := client.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "IMAGE_SIGNING_DEPENDENCY_POLICY", "DEPENDENCY_CFIMAGES_POLICY")
	}
	return cfg, err
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (signer api.Signer, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "image.sign"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return client.NewWithGate(in.Settings, in.Client, gate), nil
}
