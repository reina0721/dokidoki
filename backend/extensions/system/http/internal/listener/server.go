package listener

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	transporttls "github.com/reina0721/dokidoki/backend/extensions/system/http/internal/tls"
)

type Config = transporttls.Settings

type Server struct {
	config    Config
	handler   func() (http.Handler, error)
	log       *slog.Logger
	launch    func(func(context.Context) error) error
	lifecycle sync.Mutex
	running   *listener
}

type listener struct {
	server   *http.Server
	socket   net.Listener
	cancel   context.CancelCauseFunc
	requests *requests
	done     chan struct{}
}

// New defers building the handler until dependencies have started.
func New(cfg Config, handler func() (http.Handler, error), log *slog.Logger, launch func(func(context.Context) error) error) (*Server, error) {
	if handler == nil || log == nil || launch == nil {
		return nil, errors.New("HTTP listener requires a handler factory, logger and Serve task launcher")
	}
	if cfg.TLSMode != "direct" && cfg.TLSMode != "proxy" {
		return nil, fmt.Errorf("unknown HTTP TLS mode %q", cfg.TLSMode)
	}
	return &Server{config: cfg, handler: handler, log: log, launch: launch}, nil
}

func (s *Server) Start(ctx context.Context) error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.running != nil {
		return errors.New("HTTP listener is already running")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	handler, err := s.handler()
	if err != nil {
		return fmt.Errorf("build HTTP handler: %w", err)
	}
	if handler == nil {
		return errors.New("HTTP handler factory returned nil")
	}
	var tlsConfig *tls.Config
	if s.config.TLSMode == "direct" {
		cert := s.config.Certificate
		if cert == nil {
			cert, err = transporttls.Localhost()
			if err != nil {
				return err
			}
			s.log.Info("using a temporary localhost TLS certificate")
		}
		if err := transporttls.Validate(cert); err != nil {
			return err
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{*cert}}
	}
	var lc net.ListenConfig
	socket, err := lc.Listen(ctx, "tcp", s.config.Address)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, socket.Close())
	}
	tracker := &requests{handler: handler, done: make(chan struct{})}
	srv := &http.Server{
		Addr: s.config.Address, Handler: tracker, TLSConfig: tlsConfig,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 75 * time.Second,
		MaxHeaderBytes: 64 << 10,
	}
	running := &listener{server: srv, socket: socket, requests: tracker, done: make(chan struct{})}
	s.running = running
	initialized := make(chan struct{})
	if err := s.launch(func(runtime context.Context) error {
		base, cancel := context.WithCancelCause(runtime)
		srv.BaseContext = func(net.Listener) context.Context { return base }
		running.cancel = cancel
		close(initialized)
		var err error
		if tlsConfig != nil {
			err = srv.ServeTLS(socket, "", "")
		} else {
			err = srv.Serve(socket)
		}
		// ServeTLS can fail during protocol setup before Serve takes ownership.
		_ = socket.Close()
		close(running.done)
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	}); err != nil {
		s.running = nil
		return errors.Join(err, socket.Close())
	}
	<-initialized
	s.log.Info("HTTP listening", "address", socket.Addr().String(), "tls", tlsConfig != nil)
	return nil
}
