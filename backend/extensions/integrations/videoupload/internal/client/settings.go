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
	endpoint, _ := s.Lookup("CF_STREAM_TUS_ENDPOINT_URL")
	token, _ := s.Lookup("CF_STREAM_TOKEN")
	budget, err := dependency.LoadPolicy(s, "VIDEO_UPLOAD_DEPENDENCY_POLICY", "DEPENDENCY_CFSTREAM_POLICY")
	return Settings{Endpoint: endpoint, Token: token, Budget: budget}, err
}
