package elasticvideo

import (
	"context"
	"errors"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/index"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/transport"
)

type Settings = transport.Settings

func Load(ctx context.Context, section configport.Section) (Settings, error) {
	return transport.Load(ctx, section)
}

func Register(s Settings, client *http.Client) (api.Reader, api.Writer, error) {
	if client == nil {
		return nil, nil, errors.New("video search HTTP client is not configured")
	}
	instance := index.New(s.Index, transport.New(s.Hosts, s.User, s.Password, client.Transport))
	return instance, instance, nil
}
