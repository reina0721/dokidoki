package cloudflare

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

type Settings struct {
	Budget        dependency.Policy
	Endpoint      string
	EndpointField string
	Token         string
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	endpoint, field, err := configport.Alias(s, "VIDEO_UPLOAD_ENDPOINT", "CF_STREAM_TUS_ENDPOINT_URL")
	if err != nil {
		return Settings{}, err
	}
	token, _, err := configport.Alias(s, "VIDEO_UPLOAD_BEARER_TOKEN", "CF_STREAM_TOKEN")
	return Settings{Endpoint: endpoint, EndpointField: field, Token: token}, err
}
