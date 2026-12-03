package cfstream

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return client.Load(ctx, s)
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Channels dependency.Channels
}

func Bind(in Inputs) (creator api.Creator, err error) {
	var gate dependency.Gate
	if in.Channels != nil {
		gate = in.Channels.Channel("cfstream")
	}
	return client.NewWithGate(in.Settings, in.Client, gate), nil
}
