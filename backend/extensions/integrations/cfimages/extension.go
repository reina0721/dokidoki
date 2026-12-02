package cfimages

import (
	"context"
	"io"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return client.Load(ctx, s)
}

func Register(s Settings, transport *http.Client) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	return Bind(s, transport, nil)
}

func Bind(s Settings, transport *http.Client, channels dependency.Channels) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	return BindSources(s, transport, channels, nil, nil)
}
func BindSources(s Settings, transport *http.Client, channels dependency.Channels, source clock.Source, random io.Reader) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	var gate dependency.Gate
	if channels != nil {
		gate = channels.Channel("cfimages")
	}
	signer := client.NewWithSources(s, transport, gate, source, random)
	return signer, signer, signer, nil
}
