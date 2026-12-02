package pool

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func Register(out spi.UnitSink, transport http.RoundTripper) (*http.Client, error) {
	var owned *http.Transport
	if base, ok := transport.(*http.Transport); ok {
		owned = base.Clone()
		transport = owned
	}
	unit := host.Unit{ID: "system.outboundhttp.client"}
	if owned != nil {
		unit.Init = func(_ context.Context, resources host.ResourceScope, _ host.TaskScope) error {
			return resources.Defer("idle HTTP connections", func(context.Context) error { owned.CloseIdleConnections(); return nil })
		}
	}
	if err := out.Add(unit); err != nil {
		return nil, err
	}
	return &http.Client{Transport: transport}, nil
}
