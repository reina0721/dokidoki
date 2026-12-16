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
type ErrorHandlers = router.ErrorHandlers

func NewRoutes() *Routes                                           { return &Routes{} }
func NewLayers() *Layers                                           { return &Layers{} }
func NewErrorHandlers() *ErrorHandlers                             { return &ErrorHandlers{} }
func Load(ctx context.Context, s config.Section) (Settings, error) { return transporttls.Load(ctx, s) }

type Inputs struct {
	Units          spi.UnitSink
	Settings       Settings
	Routes         *Routes
	Layers         *Layers
	ErrorHandlers  *ErrorHandlers
	AttachedStream AttachedStream
	Logger         *slog.Logger
	Observer       telemetry.Observer
}

func Bind(in Inputs) error {
	routes := in.Routes
	if routes == nil {
		routes = NewRoutes()
	}
	for _, ar := range in.AttachedStream.Routes {
		if err := routes.AddOwnedRoute(ar.Owner, ar.Route); err != nil {
			return err
		}
	}
	handler, err := routes.BuildWithErrors(in.Layers, in.ErrorHandlers)
	if err != nil {
		return err
	}
	if in.Logger != nil {
		switch registry := in.Logger.Handler().(type) {
		case interface {
			RegisterOperationsForOwner(string, []operation.Info) error
		}:
			if err := registry.RegisterOperationsForOwner("system.http.accept", routes.Operations()); err != nil {
				return err
			}
		case interface{ RegisterOperations([]operation.Info) error }:
			if err := registry.RegisterOperations(routes.Operations()); err != nil {
				return err
			}
		}
	}
	return registerHTTPListenerWithPreDrain(in.Units, in.Settings, handler, in.Logger, "system.http.accept", in.Observer, nil, in.AttachedStream.Drain)
}

func registerListener(out spi.UnitSink, cfg Settings, handler stdhttp.Handler, log *slog.Logger, owner string, observer telemetry.Observer) error {
	return registerHTTPListener(out, cfg, handler, log, owner, observer, nil)
}

func registerHTTPListener(out spi.UnitSink, cfg Settings, handler stdhttp.Handler, log *slog.Logger, owner string, observer telemetry.Observer, controlCA *x509.CertPool) error {
	return registerHTTPListenerWithPreDrain(out, cfg, handler, log, owner, observer, controlCA, nil)
}

func registerHTTPListenerWithPreDrain(out spi.UnitSink, cfg Settings, handler stdhttp.Handler, log *slog.Logger, owner string, observer telemetry.Observer, controlCA *x509.CertPool, preDrain func(context.Context) error) error {
	var server *listener.Server
	private := owner == "system.http.metrics" || controlCA != nil
	stop := func(ctx context.Context) error {
		if server == nil {
			return nil
		}
		if preDrain != nil {
			_ = preDrain(ctx)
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
					sanitized := listener.SanitizeError(err)
					log.ErrorContext(ctx, message, "error", sanitized)
					return host.Once(tasks, message, false, func(context.Context) error {
						if sanitized != "" {
							return errors.New(message + ": " + sanitized)
						}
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
