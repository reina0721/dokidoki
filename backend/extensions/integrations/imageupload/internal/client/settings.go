package client

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

type Settings struct {
	Budget   dependency.Policy
	Endpoint string
	Token    string
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	endpoint, _ := s.Lookup("CF_IMAGES_ENDPOINT_URL")
	token, _ := s.Lookup("CF_IMAGES_TOKEN")
	budget, err := dependency.LoadPolicy(s, "IMAGE_SIGNING_DEPENDENCY_POLICY", "DEPENDENCY_CFIMAGES_POLICY")
	return Settings{Endpoint: endpoint, Token: token, Budget: budget}, err
}
