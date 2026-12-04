// Package imagegateway signs asset-owner tickets with a JSON control service.
package imagegateway

import (
	"context"

	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/imagegateway/internal/gateway"
)

type Settings struct {
	Endpoint, Token string
	Budget          dependency.Policy
}

func Load(ctx context.Context, s config.Section) (Settings, error) {
	endpoint, _ := s.Lookup("IMAGE_GATEWAY_ENDPOINT")
	token, _ := s.Lookup("IMAGE_GATEWAY_BEARER_TOKEN")
	budget, err := dependency.LoadPolicy(s, "IMAGE_SIGNING_DEPENDENCY_POLICY", "")
	if err != nil {
		return Settings{}, err
	}
	return Settings{endpoint, token, budget}, ctx.Err()
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (result media.ImageIssuer, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "image.sign"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return gateway.Service{Endpoint: in.Settings.Endpoint, Token: in.Settings.Token, Client: in.Client, Gate: gate}, nil
}
