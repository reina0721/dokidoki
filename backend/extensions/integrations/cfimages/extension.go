package cfimages

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return client.Load(ctx, s)
}

func Register(s Settings, transport *http.Client) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	signer := client.New(s, transport)
	return signer, signer, signer, nil
}
