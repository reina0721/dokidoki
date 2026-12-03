package outboundhttp

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/outboundhttp/internal/pool"
)

type Inputs struct {
	Units    spi.UnitSink
	Observer telemetry.Observer
}

func Bind(in Inputs) (borrowed *http.Client, err error) {
	client, err := pool.Register(in.Units, http.DefaultTransport)
	if err == nil && in.Observer != nil {
		client.Transport = pool.Observe(client.Transport, in.Observer)
	}
	return client, err
}
