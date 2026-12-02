package cfstream

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return client.Load(ctx, s)
}

func Register(s Settings, transport *http.Client) (api.Creator, error) {
	return client.New(s, transport), nil
}
