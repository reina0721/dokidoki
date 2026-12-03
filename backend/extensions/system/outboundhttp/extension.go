package outboundhttp

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/outboundhttp/internal/pool"
)

type Settings = pool.Settings

func Load(ctx context.Context, section config.Section) (Settings, error) {
	return pool.Load(ctx, section)
}

type Inputs struct {
	Settings Settings
	Units    spi.UnitSink
	Observer telemetry.Observer
}

func Bind(in Inputs) (borrowed *http.Client, err error) {
	client, err := pool.RegisterWithSettings(in.Units, http.DefaultTransport, in.Settings)
	if err == nil && in.Observer != nil {
		client.Transport = pool.Observe(client.Transport, in.Observer)
	}
	return client, err
}
