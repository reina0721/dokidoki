// Package indexworker runs bounded video-index reconciliation and inventory.
package indexworker

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Ledger interface {
	Prepare(context.Context) error
	LeaseDuration() time.Duration
	Claim(context.Context) (indexstate.Claim, bool, error)
	Owns(context.Context, indexstate.Claim) (bool, error)
	Fence(context.Context, int64) error
	Finish(context.Context, indexstate.Claim) (bool, error)
	Fail(context.Context, indexstate.Claim, string) (bool, error)
	Recheck(context.Context, int64) error
}

type Restorer interface {
	RestoreIndex(context.Context, int64, func(context.Context) error) error
}
type PageReader interface {
	Page(context.Context) (Page, error)
}

var ErrClaimLost = errors.New("video index repair claim superseded")

type worker struct {
	settings  Settings
	ledger    Ledger
	restore   Restorer
	inventory PageReader
	waiter    clock.Waiter
	enabled   func() bool
	prepared  bool

	mu                  sync.Mutex
	scheduled, stopping bool
	cancel              context.CancelFunc
	drained             chan struct{}
}

func Unit(s Settings, l Ledger, r Restorer, inventory PageReader, waiter clock.Waiter) (host.Unit, error) {
	return UnitWithEnabled(s, l, r, inventory, waiter, nil)
}

func UnitWithEnabled(s Settings, l Ledger, r Restorer, inventory PageReader, waiter clock.Waiter, enabled func() bool) (host.Unit, error) {
	if l == nil || r == nil || inventory == nil {
		return host.Unit{}, errors.New("missing video index worker dependency")
	}
	if err := s.validate(l.LeaseDuration()); err != nil {
		return host.Unit{}, err
	}
	w := &worker{settings: s, ledger: l, restore: r, inventory: inventory, waiter: waiter, enabled: enabled, drained: make(chan struct{})}
	return host.Unit{ID: "domains.videos.index-worker", Init: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		if w.enabled != nil && !w.enabled() {
			return nil
		}
		if err := l.Prepare(ctx); err != nil {
			return err
		}
		w.prepared = true
		return nil
	}, Start: w.start, Quiesce: w.quiesce}, nil
}

func (w *worker) start(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopping || w.scheduled {
		return errors.New("video index worker already scheduled or stopped")
	}
	if err := tasks.Go("reconcile", true, w.run); err != nil {
		return err
	}
	w.scheduled = true
	return nil
}

func (w *worker) quiesce(ctx context.Context) error {
	w.mu.Lock()
	w.stopping = true
	if w.cancel != nil {
		w.cancel()
	}
	scheduled := w.scheduled
	w.mu.Unlock()
	if !scheduled {
		return nil
	}
	select {
	case <-w.drained:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *worker) run(taskCtx context.Context) error {
	ctx, cancel := context.WithCancel(taskCtx)
	w.mu.Lock()
	w.cancel = cancel
	if w.stopping {
		cancel()
	}
	w.mu.Unlock()
	var err error
	func() {
		defer close(w.drained)
		err = w.loop(ctx)
	}()
	stopped := ctx.Err() != nil
	cancel()
	if !stopped && err != nil {
		return errors.New("video index worker wait failed")
	}
	// Quiesce drains before the host cancels its task scope. Keep its critical
	// supervisor attached until that cancellation is observable.
	<-taskCtx.Done()
	return nil
}

func (w *worker) loop(ctx context.Context) error {
	next := time.Now().Add(w.settings.InventoryInterval)
	for ctx.Err() == nil {
		if w.enabled != nil && !w.enabled() {
			if err := clock.Wait(ctx, w.waiter, w.settings.Poll); err != nil {
				return err
			}
			continue
		}
		if !w.prepared {
			prepCtx, cancel := context.WithTimeout(ctx, w.settings.AttemptTimeout)
			prepErr := w.ledger.Prepare(prepCtx)
			cancel()
			if prepErr != nil {
				if err := clock.Wait(ctx, w.waiter, w.settings.Poll); err != nil {
					return err
				}
				continue
			}
			w.prepared = true
		}
		if !time.Now().Before(next) {
			scan, cancel := context.WithTimeout(ctx, w.settings.AttemptTimeout)
			_, _ = w.inventory.Page(scan) // an interrupted page retains its checkpoint
			cancel()
			next = time.Now().Add(w.settings.InventoryInterval)
		}
		selection, cancel := context.WithTimeout(ctx, w.settings.AttemptTimeout)
		claim, found, err := w.ledger.Claim(selection)
		cancel()
		if err == nil && found {
			if err = RunClaim(ctx, w.settings.AttemptTimeout, w.ledger, w.restore, claim); err == nil {
				continue
			}
		}
		delay := min(w.settings.Poll, time.Until(next))
		if delay > 0 {
			if err := clock.Wait(ctx, w.waiter, delay); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

// RunClaim fences and settles one attempt owned by the worker.
func RunClaim(ctx context.Context, timeout time.Duration, ledger Ledger, restore Restorer, c indexstate.Claim) error {
	call, cancel := context.WithTimeout(ctx, timeout)
	touched := false
	err := restore.RestoreIndex(call, c.ID, func(tx context.Context) error {
		if err := ledger.Fence(tx, c.ID); err != nil {
			return err
		}
		ok, err := ledger.Owns(tx, c)
		if err != nil {
			return err
		}
		if !ok {
			return ErrClaimLost
		}
		// The next instruction in RestoreIndex can perform external I/O,
		// including in an attempt whose response or commit is lost.
		touched = true
		return nil
	})
	expired := errors.Is(call.Err(), context.DeadlineExceeded)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	} // leave the durable claim for takeover

	settle, done := context.WithTimeout(ctx, timeout)
	defer done()
	matched := false
	var storeErr error
	switch {
	case err == nil:
		matched, storeErr = ledger.Finish(settle, c)
	case !errors.Is(err, ErrClaimLost):
		matched, storeErr = ledger.Fail(settle, c, failure(err, touched, expired))
	}
	if storeErr != nil {
		return storeErr
	}
	if !matched && touched {
		return ledger.Recheck(settle, c.ID)
	}
	return nil
}

func failure(err error, touched, expired bool) string {
	var reason interface {
		error
		IndexStorageFailure() string
	}
	classified := errors.As(err, &reason)
	switch {
	case errors.Is(err, transaction.ErrCommitUnconfirmed) || classified && reason.IndexStorageFailure() == "uncertain":
		return "uncertain"
	case expired || errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case !touched || classified && reason.IndexStorageFailure() == "database":
		return "database"
	default:
		return "upstream"
	}
}
