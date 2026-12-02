package outboundhttp

import (
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/outboundhttp/internal/pool"
	"net/http"
)

func Register(out spi.UnitSink) (*http.Client, error) {
	return pool.Register(out, http.DefaultTransport)
}
