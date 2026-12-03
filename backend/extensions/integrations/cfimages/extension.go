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

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Channels dependency.Channels
	Clock    clock.Source
	Random   io.Reader
}

type Outputs struct {
	Avatar     api.Avatar
	VideoCover api.VideoCover
	GroupCover api.GroupCover
}

// Register preserves the embedding API that uses the system clock and entropy.
func Register(settings Settings, transport *http.Client) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	return Bind(settings, transport, nil)
}

func Bind(settings Settings, transport *http.Client, channels dependency.Channels) (api.Avatar, api.VideoCover, api.GroupCover, error) {
	ports, err := BindSources(Inputs{Settings: settings, Client: transport, Channels: channels})
	return ports.Avatar, ports.VideoCover, ports.GroupCover, err
}

func BindSources(in Inputs) (result Outputs, err error) {
	var gate dependency.Gate
	if in.Channels != nil {
		gate = in.Channels.Channel("cfimages")
	}
	signer := client.NewWithSources(in.Settings, in.Client, gate, in.Clock, in.Random)
	return Outputs{Avatar: signer, VideoCover: signer, GroupCover: signer}, nil
}
