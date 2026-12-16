package listener

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

const (
	defaultShutdownGrace = 15 * time.Second
	forcedCleanupGrace   = 6 * time.Second
)

func (s *Server) Stop(ctx context.Context) error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.running == nil {
		return nil
	}
	r := s.running
	s.running = nil
	grace := s.config.DrainTimeout
	if grace <= 0 {
		grace = defaultShutdownGrace
	}
	preStop := s.config.PreStopDelay
	if s.metrics || s.controlAuthorities != nil || preStop < 0 {
		preStop = 0
	}
	return r.stopWithPreStop(ctx, preStop, grace, s.log)
}

func (r *listener) stop(ctx context.Context, grace time.Duration, log *slog.Logger) error {
	return r.stopWithPreStop(ctx, 0, grace, log)
}

func (r *listener) stopWithPreStop(ctx context.Context, preStopDelay, grace time.Duration, log *slog.Logger) error {
	// Optional pre-stop readiness-flip grace delay keeps the socket accepting last-flight
	// load-balancer traffic briefly after /readyz has flipped to 503 during host quiescence.
	if preStopDelay > 0 && ctx.Err() == nil {
		waitDur := preStopDelay
		if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
			if rem := time.Until(deadline); rem > 0 {
				waitDur = min(waitDur, rem/4)
			} else {
				waitDur = 0
			}
		}
		if waitDur > 0 {
			timer := time.NewTimer(waitDur)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
			}
		}
	}

	drain, cancel := context.WithTimeout(ctx, grace)
	err := r.server.Shutdown(drain)
	cancel()
	done := r.requests.seal()
	r.cancel(err)
	if err != nil {
		err = errors.Join(err, r.server.Close())
	}
	// Closing sockets cancels request contexts. A handler may still be
	// running its own bounded compensation after its request was canceled.
	cleanup, finish := context.WithTimeout(ctx, forcedCleanupGrace)
	defer finish()
	select {
	case <-done:
	case <-cleanup.Done():
		if active := r.requests.count(); active != 0 {
			log.ErrorContext(listenerOperation(ctx, r.owner), "HTTP handlers still running after drain", "count", active)
			err = errors.Join(err, fmt.Errorf("%d HTTP handlers still running: %w", active, cleanup.Err()))
		}
	}
	select {
	case <-r.done:
	case <-cleanup.Done():
		// Also close a socket if shutdown raced the start of Serve.
		_ = r.socket.Close()
		err = errors.Join(err, cleanup.Err())
	}
	return err
}
