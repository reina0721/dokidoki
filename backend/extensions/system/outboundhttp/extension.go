package outboundhttp

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/outboundhttp/internal/pool"
)

func Register(out spi.UnitSink) (*http.Client, error) {
	return Bind(out, nil)
}

func Bind(out spi.UnitSink, observer telemetry.Observer) (*http.Client, error) {
	client, err := pool.Register(out, http.DefaultTransport)
	if err == nil && observer != nil {
		client.Transport = pool.Observe(client.Transport, observer)
	}
	return client, err
}
