// Package http registers the HTTP entrypoint and its typed contribution receivers.
package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/http/internal/listener"
	"github.com/reina0721/dokidoki/backend/extensions/system/http/internal/router"
	transporttls "github.com/reina0721/dokidoki/backend/extensions/system/http/internal/tls"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = transporttls.Settings
type Routes = router.Routes
type Layers = router.Layers

func NewRoutes() *Routes                                           { return &Routes{} }
func NewLayers() *Layers                                           { return &Layers{} }
func Load(ctx context.Context, s config.Section) (Settings, error) { return transporttls.Load(ctx, s) }

func Register(out spi.UnitSink, cfg Settings, routes *Routes, layers *Layers, log *slog.Logger) error {
	handler, err := routes.Build(layers)
	if err != nil {
		return err
	}
	var server *listener.Server
	stop := func(ctx context.Context) error {
		if server == nil {
			return nil
		}
		return server.Stop(ctx)
	}
	return out.Add(host.Unit{ID: "system.http.accept", Quiesce: stop,
		Start: func(ctx context.Context, resources host.ResourceScope, tasks host.TaskScope) error {
			run, err := listener.New(cfg, func() (stdhttp.Handler, error) { return handler, nil }, log, func(serve func(context.Context) error) error {
				return tasks.Go("serve", true, serve)
			})
			if err != nil {
				return err
			}
			server = run
			if err = server.Start(ctx); err != nil {
				return err
			}
			if err = resources.Defer("listener", stop); err != nil {
				return errors.Join(err, stop(context.WithoutCancel(ctx)))
			}
			return nil
		},
	})
}
