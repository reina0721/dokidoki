package index

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

var errStopping = errors.New("video index discovery stopped")
var errDiscovery = errors.New("video index discovery failed")
var errEarlierBudget = errors.New("earlier discovery budget expired")

// Only the read principal owns cluster metadata. Writers borrow its selection.
type discovery struct {
	cached  atomic.Pointer[string]
	mu      sync.Mutex
	pending *attempt
	stopped chan struct{}
	closed  bool
}

type attempt struct {
	done     chan struct{}
	cancel   context.CancelFunc
	waiters  int
	retiring bool
	finished bool
	deadline time.Time
	expired  bool
	name     string
	err      error
}

// The second result identifies an upstream failure for the logical operation's
// channel. Leaving another caller's active discovery is a local wait outcome.
func (s *Index) indexName(ctx context.Context) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if s.index != "" {
		return s.index, false, nil
	}
	d := s.lookup
	for {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		select {
		case <-d.stopped:
			return "", false, errStopping
		default:
		}
		if cached := d.cached.Load(); cached != nil {
			return *cached, false, nil
		}
		d.mu.Lock()
		if d.closed {
			d.mu.Unlock()
			return "", false, errStopping
		}
		if cached := d.cached.Load(); cached != nil {
			d.mu.Unlock()
			return *cached, false, nil
		}
		f := d.pending
		if f == nil {
			// Keep trace values and the admitted operation's total node budget.
			// Explicit cancellation is shared only after the last waiter leaves.
			work := context.WithoutCancel(ctx)
			var cancel context.CancelFunc
			deadline, limited := ctx.Deadline()
			if limited {
				work, cancel = context.WithDeadline(work, deadline)
			} else {
				work, cancel = context.WithCancel(work)
			}
			f = &attempt{done: make(chan struct{}), cancel: cancel, deadline: deadline}
			d.pending = f
			go s.resolve(work, f)
		}
		if f.retiring {
			d.mu.Unlock()
			select {
			case <-ctx.Done():
				return "", false, ctx.Err()
			case <-d.stopped:
				return "", false, errStopping
			case <-f.done:
				continue
			}
		}
		f.waiters++
		d.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-d.stopped:
		case <-f.done:
		}
		name, charge, err := d.leave(ctx, f)
		if err != errEarlierBudget {
			return name, charge, err
		}
	}
}

func (d *discovery) leave(ctx context.Context, f *attempt) (string, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f.waiters--
	if d.closed {
		return "", false, errStopping
	}
	if err := ctx.Err(); err != nil {
		last := f.waiters == 0 && d.pending == f
		if last {
			if f.finished {
				d.pending = nil
			} else {
				f.retiring = true
				f.cancel()
			}
		}
		own, _ := ctx.Deadline()
		sameBudget := f.expired && err == context.DeadlineExceeded && own.Equal(f.deadline)
		return "", last && !f.finished || sameBudget, err
	}
	if f.expired {
		if own, ok := ctx.Deadline(); ok && !own.After(f.deadline) {
			return "", own.Equal(f.deadline), context.DeadlineExceeded
		}
		return "", false, errEarlierBudget
	}
	// A result earns its place in the cache only when a live caller accepts
	// it. A late successful response to an abandoned attempt is discarded.
	if f.err == nil && d.pending == f {
		name := f.name // Cache the string alone; the attempt owns request context values.
		d.cached.Store(&name)
		d.pending = nil
	}
	return f.name, true, f.err
}

func (s *Index) resolve(ctx context.Context, f *attempt) {
	name, err := "", errDiscovery
	defer func() {
		if recover() != nil {
			name, err = "", errDiscovery
		}
		d := s.lookup
		d.mu.Lock()
		defer d.mu.Unlock()
		f.expired = ctx.Err() == context.DeadlineExceeded
		if f.expired {
			name, err = "", context.DeadlineExceeded
		}
		f.name, f.err, f.finished = name, err, true
		if f.retiring || err != nil || d.closed {
			d.pending = nil
		}
		close(f.done)
		f.cancel()
	}()
	name, err = s.discover(ctx)
}

// StopDiscovery joins the sole outstanding metadata request within the host's
// quiesce or rollback deadline. A non-cooperative transport holds this one slot.
func (s *Index) StopDiscovery(ctx context.Context) error {
	d := s.lookup
	if d == nil {
		return nil
	}
	d.mu.Lock()
	if !d.closed {
		d.closed = true
		close(d.stopped)
	}
	f := d.pending
	if f != nil {
		f.cancel()
	}
	d.mu.Unlock()
	if f == nil {
		return nil
	}
	select {
	case <-f.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
