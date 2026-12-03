package elasticvideo

import (
	"context"
	"errors"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/index"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/internal/transport"
)

type Settings = transport.Settings

func Load(ctx context.Context, section configport.Section) (Settings, error) {
	return transport.Load(ctx, section)
}

func Register(s Settings, client *http.Client) (api.Reader, api.Writer, error) {
	return Bind(s, client, nil)
}

func Bind(s Settings, client *http.Client, channels dependency.Channels) (api.Reader, api.Writer, error) {
	instance, err := bindIndex(s, client, legacyGate(channels))
	if err != nil {
		return nil, nil, err
	}
	return instance, instance, nil
}

func bindIndex(s Settings, client *http.Client, gate dependency.Gate) (*index.Index, error) {
	if client == nil {
		return nil, errors.New("video search HTTP client is not configured")
	}
	return index.NewGated(s.Index, transport.New(s.Hosts, s.User, s.Password, client.Transport), gate), nil
}

func legacyGate(c dependency.Channels) dependency.Gate {
	if c == nil {
		return nil
	}
	return c.Channel("elasticvideo")
}
