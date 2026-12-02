// Package http registers the HTTP entrypoint and its typed contribution receivers.
package http

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/http/internal/listener"
	"github.com/reina0721/dokidoki/backend/extensions/system/http/internal/router"
	transporttls "github.com/reina0721/dokidoki/backend/extensions/system/http/internal/tls"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type Settings = transporttls.Settings
type Routes = router.Routes
type Layers = router.Layers

func NewRoutes() *Routes                                           { return &Routes{} }
func NewLayers() *Layers                                           { return &Layers{} }
func Load(ctx context.Context, s config.Section) (Settings, error) { return transporttls.Load(ctx, s) }

func Register(out spi.UnitSink, cfg Settings, routes *Routes, layers *Layers, log *slog.Logger) error {
	return Bind(out, cfg, routes, layers, log, nil)
}

func Bind(out spi.UnitSink, cfg Settings, routes *Routes, layers *Layers, log *slog.Logger, observer telemetry.Observer) error {
	handler, err := routes.Build(layers)
	if err != nil {
		return err
	}
	if log != nil {
		if registry, ok := log.Handler().(interface{ RegisterOperations([]operation.Info) error }); ok {
			if err := registry.RegisterOperations(routes.Operations()); err != nil {
				return err
			}
		}
	}
	return registerListener(out, cfg, handler, log, "system.http.accept", observer)
}

func registerListener(out spi.UnitSink, cfg Settings, handler stdhttp.Handler, log *slog.Logger, owner string, observer telemetry.Observer) error {
	return registerHTTPListener(out, cfg, handler, log, owner, observer, nil)
}

func registerHTTPListener(out spi.UnitSink, cfg Settings, handler stdhttp.Handler, log *slog.Logger, owner string, observer telemetry.Observer, controlCA *x509.CertPool) error {
	var server *listener.Server
	private := owner == "system.http.metrics" || controlCA != nil
	stop := func(ctx context.Context) error {
		if server == nil {
			return nil
		}
		start := time.Now()
		err := server.Stop(ctx)
		if observer != nil && errors.Is(err, context.DeadlineExceeded) {
			observer.Record(ctx, telemetry.Sample{Signal: "http.drain", Operation: "shutdown", Outcome: "timeout", Duration: time.Since(start)})
		}
		return err
	}
	return out.Add(host.Unit{ID: owner, Quiesce: stop,
		Start: func(ctx context.Context, resources host.ResourceScope, tasks host.TaskScope) error {
			run, err := listener.New(cfg, func() (stdhttp.Handler, error) { return handler, nil }, log, func(serve func(context.Context) error) error {
				return tasks.Go("serve", !private, serve)
			})
			if err != nil {
				return err
			}
			server = run
			if controlCA != nil {
				server.ForLogControl(controlCA)
			}
			if owner == "system.http.metrics" {
				server.ForMetrics()
			}
			if err = server.Start(ctx); err != nil {
				if private && ctx.Err() == nil {
					message := "metrics listener unavailable"
					if controlCA != nil {
						message = "log control listener unavailable"
					}
					log.ErrorContext(ctx, message)
					return host.Once(tasks, message, false, func(context.Context) error {
						return errors.New(message)
					})
				}
				return err
			}
			if err = resources.Defer("listener", stop); err != nil {
				return errors.Join(err, stop(context.WithoutCancel(ctx)))
			}
			return nil
		},
	})
}
