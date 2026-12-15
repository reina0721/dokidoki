package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	stdhttp "net/http"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/system/http/internal/listener"
	"github.com/reina0721/dokidoki/backend/extensions/system/http/internal/router"
	transporttls "github.com/reina0721/dokidoki/backend/extensions/system/http/internal/tls"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type StreamSettings = transporttls.StreamSettings
type StreamRoutes = router.StreamRoutes
type DrainHooks = listener.DrainHooks

func NewStreamRoutes() *StreamRoutes { return &StreamRoutes{} }
func NewDrainHooks() *DrainHooks     { return listener.NewDrainHooks() }

func LoadStream(ctx context.Context, s config.Section) (StreamSettings, error) {
	return transporttls.LoadStream(ctx, s)
}

// AttachedRoute pairs a primary-listener streaming route with its contributing owner.
type AttachedRoute struct {
	Owner string
	Route transport.Route
}

// AttachedStream carries streaming routes and reverse-quiesce drain hooks to
// system.http.accept when REALTIME_LISTEN_PORT is unset (single-port mode).
type AttachedStream struct {
	Routes []AttachedRoute
	Drain  func(context.Context) error
}

type attachedStreamGate struct {
	mu     sync.Mutex
	sealed bool
	wg     sync.WaitGroup
}

func (g *attachedStreamGate) enter() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sealed {
		return false
	}
	g.wg.Add(1)
	return true
}

func (g *attachedStreamGate) leave() {
	g.wg.Done()
}

func (g *attachedStreamGate) seal() {
	g.mu.Lock()
	g.sealed = true
	g.mu.Unlock()
}

type StreamInputs struct {
	Units      spi.UnitSink
	Settings   StreamSettings
	Routes     *StreamRoutes
	DrainHooks *DrainHooks
	Logger     *slog.Logger
	Observer   telemetry.Observer
}

// BindStream registers the dedicated long-lived streaming HTTP listener
// ("system.http.stream"). When REALTIME_LISTEN_PORT is unset, the dedicated
// port stays dormant and streaming routes + drain hooks attach to system.http.accept.
func BindStream(in StreamInputs) (attached AttachedStream, err error) {
	const owner = "system.http.stream"
	if in.Units == nil {
		return AttachedStream{}, errors.New("system.http.stream requires unit sink")
	}
	routes := in.Routes
	if routes == nil {
		routes = NewStreamRoutes()
	}
	handler, err := routes.Build()
	if err != nil {
		return AttachedStream{}, err
	}
	if in.Logger != nil {
		switch registry := in.Logger.Handler().(type) {
		case interface {
			RegisterOperationsForOwner(string, []operation.Info) error
		}:
			if err := registry.RegisterOperationsForOwner(owner, routes.Operations()); err != nil {
				return AttachedStream{}, err
			}
		case interface{ RegisterOperations([]operation.Info) error }:
			if err := registry.RegisterOperations(routes.Operations()); err != nil {
				return AttachedStream{}, err
			}
		}
	}
	hooks := in.DrainHooks.Snapshot()
	if in.Settings.Address == "" {
		if err := in.Units.Add(host.Unit{ID: owner}); err != nil {
			return AttachedStream{}, err
		}
		return buildAttachedStream(routes.Items(), hooks, in.Settings.DrainGrace, in.Logger), nil
	}
	var server *listener.StreamServer
	stop := func(ctx context.Context) error {
		if server == nil {
			return nil
		}
		return server.Stop(ctx)
	}
	if err := in.Units.Add(host.Unit{
		ID:      owner,
		Quiesce: stop,
		Start: func(ctx context.Context, resources host.ResourceScope, tasks host.TaskScope) error {
			run, err := listener.NewStreamServer(
				in.Settings,
				func() (stdhttp.Handler, error) { return handler, nil },
				hooks,
				in.Logger,
				in.Observer,
				func(serve func(context.Context) error) error {
					return tasks.Go("serve-stream", true, serve)
				},
			)
			if err != nil {
				return err
			}
			server = run
			if err = server.Start(ctx); err != nil {
				return err
			}
			if err = resources.Defer("stream-listener", stop); err != nil {
				return errors.Join(err, stop(context.WithoutCancel(ctx)))
			}
			return nil
		},
	}); err != nil {
		return AttachedStream{}, err
	}
	return AttachedStream{}, nil
}

func buildAttachedStream(items []router.OwnedStreamRoute, hooks []realtime.DrainHook, drainGrace time.Duration, log *slog.Logger) AttachedStream {
	if len(items) == 0 && len(hooks) == 0 {
		return AttachedStream{}
	}
	if drainGrace <= 0 {
		drainGrace = transporttls.DefaultRealtimeDrainGraceSeconds * time.Second
	}
	gate := &attachedStreamGate{}
	attachedRoutes := make([]AttachedRoute, 0, len(items))
	for _, item := range items {
		sr := item.Route
		wrapped := stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
			if !gate.enter() {
				stdhttp.Error(w, stdhttp.StatusText(stdhttp.StatusServiceUnavailable), stdhttp.StatusServiceUnavailable)
				return
			}
			defer gate.leave()
			rc := stdhttp.NewResponseController(w)
			// Clear RPC listener deadlines so upgraded WebSockets and SSE streams stay alive indefinitely.
			_ = rc.SetReadDeadline(time.Time{})
			_ = rc.SetWriteDeadline(time.Time{})
			sr.Handle.ServeHTTP(w, r)
		})
		attachedRoutes = append(attachedRoutes, AttachedRoute{
			Owner: item.Owner,
			Route: transport.Route{
				ID:             sr.ID,
				Method:         sr.Method,
				Path:           sr.Path,
				OperationOwner: sr.OperationOwner,
				OperationName:  sr.OperationName,
				Streaming:      true,
				Handle:         wrapped,
			},
		})
	}

	var drainOnce sync.Once
	drainFn := func(ctx context.Context) error {
		drainOnce.Do(func() {
			gate.seal()
			graceCtx, cancel := context.WithTimeout(ctx, drainGrace)
			defer cancel()
			if len(hooks) > 0 {
				hooksDone := make(chan struct{})
				go func() {
					var wg sync.WaitGroup
					for _, hook := range hooks {
						wg.Add(1)
						go func(h realtime.DrainHook) {
							defer wg.Done()
							if err := invokeAttachedDrainHook(graceCtx, h, drainGrace); err != nil && log != nil {
								log.WarnContext(ctx, "attached realtime drain hook failed", "hook", h.ID, "error", err)
							}
						}(hook)
					}
					wg.Wait()
					close(hooksDone)
				}()
				select {
				case <-hooksDone:
				case <-graceCtx.Done():
				}
			}
			handlersDone := make(chan struct{})
			go func() {
				gate.wg.Wait()
				close(handlersDone)
			}()
			select {
			case <-handlersDone:
			case <-graceCtx.Done():
			}
		})
		return nil
	}
	return AttachedStream{
		Routes: attachedRoutes,
		Drain:  drainFn,
	}
}

func invokeAttachedDrainHook(ctx context.Context, h realtime.DrainHook, grace time.Duration) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("drain hook panic (%T)", recovered)
		}
	}()
	return h.Drain(ctx, grace)
}
