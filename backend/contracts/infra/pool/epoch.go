// Package pool provides a universal, lock-free reference-counted generation pool
// (EpochPool) shared across dynamic infrastructure hosts (datastore, objectstorage,
// cachestore, ratestore, pubsub, searchindex, and videosearch) for zero-downtime
// topology hot-swaps and deterministic shutdown draining.
package pool

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

var (
	// ErrNotInitialized reports that no active generation has been installed yet.
	ErrNotInitialized = errors.New("pool: active generation not initialized")
	// ErrClosed reports that the EpochPool has entered quiescence or closed.
	ErrClosed = errors.New("pool: generation pool closed")
)

const defaultDrainTimeout = 15 * time.Second

// Handle pins one active generation for the duration of an operation or stream.
// Callers MUST invoke Release exactly once (safe to call multiple times) when done.
type Handle[T any] struct {
	gen         uint64
	storeID     string
	driver      string
	fingerprint string
	val         T
	closeFn     func(context.Context) error

	refs       atomic.Int64
	draining   atomic.Bool
	doneCh     chan struct{}
	doneOnce   sync.Once
	closeOnce  sync.Once
	closeErr   error
	releaseGuard sync.Once
}

func newGeneration[T any](gen uint64, storeID, driver, fp string, val T, closeFn func(context.Context) error) *Handle[T] {
	return &Handle[T]{
		gen:         gen,
		storeID:     storeID,
		driver:      driver,
		fingerprint: fp,
		val:         val,
		closeFn:     closeFn,
		doneCh:      make(chan struct{}),
	}
}

func (h *Handle[T]) tryAcquire() bool {
	if h == nil || h.draining.Load() {
		return false
	}
	h.refs.Add(1)
	if h.draining.Load() {
		h.decRef()
		return false
	}
	return true
}

func (h *Handle[T]) decRef() {
	if h == nil {
		return
	}
	if h.refs.Add(-1) == 0 && h.draining.Load() {
		h.doneOnce.Do(func() { close(h.doneCh) })
	}
}

func (h *Handle[T]) startDrain() {
	if h == nil {
		return
	}
	h.draining.Store(true)
	if h.refs.Load() == 0 {
		h.doneOnce.Do(func() { close(h.doneCh) })
	}
}

func (h *Handle[T]) closeResource(ctx context.Context) error {
	if h == nil || h.closeFn == nil {
		return nil
	}
	h.closeOnce.Do(func() {
		h.closeErr = h.closeFn(ctx)
	})
	return h.closeErr
}

// NewHandle constructs a standalone reference-counted generation handle for multi-scope
// coordinators (such as system/datastore) that deduplicate physical pools across scopes.
func NewHandle[T any](gen uint64, storeID, driver, fp string, val T, closeFn func(context.Context) error) *Handle[T] {
	return newGeneration(gen, storeID, driver, fp, val, closeFn)
}

// TryAcquire pins one reference on h if it has not entered draining.
func (h *Handle[T]) TryAcquire() bool { return h.tryAcquire() }

// Release decrements one reference acquired via TryAcquire.
func (h *Handle[T]) Release() { h.decRef() }

// StartDrain marks h as draining and closes Done() immediately if refs == 0.
func (h *Handle[T]) StartDrain() { h.startDrain() }

// Draining reports whether h has entered draining state.
func (h *Handle[T]) Draining() bool { return h == nil || h.draining.Load() }

// Refs returns the current in-flight reference count.
func (h *Handle[T]) Refs() int64 {
	if h == nil {
		return 0
	}
	return h.refs.Load()
}

// Done returns a channel closed once h is draining and Refs() reaches 0.
func (h *Handle[T]) Done() <-chan struct{} { return h.doneCh }

// CloseResource invokes h's close callback at most once.
func (h *Handle[T]) CloseResource(ctx context.Context) error { return h.closeResource(ctx) }

// Gen returns the monotonically increasing generation number.
func (h *Handle[T]) Gen() uint64 { return h.gen }

// StoreID returns the physical store ID bound to this generation.
func (h *Handle[T]) StoreID() string { return h.storeID }

// Driver returns the canonical driver name of this generation.
func (h *Handle[T]) Driver() string { return h.driver }

// Fingerprint returns the target configuration fingerprint of this generation.
func (h *Handle[T]) Fingerprint() string { return h.fingerprint }

// Value returns the underlying pinned resource instance.
func (h *Handle[T]) Value() T { return h.val }

// PinnedLease wraps an acquired Handle so each caller gets an idempotent Release closure.
type PinnedLease[T any] struct {
	handle *Handle[T]
	once   sync.Once
}

// Gen returns the generation number of the pinned resource.
func (l *PinnedLease[T]) Gen() uint64 { return l.handle.gen }

// StoreID returns the physical store ID of the pinned resource.
func (l *PinnedLease[T]) StoreID() string { return l.handle.storeID }

// Driver returns the canonical driver of the pinned resource.
func (l *PinnedLease[T]) Driver() string { return l.handle.driver }

// Value returns the pinned resource value.
func (l *PinnedLease[T]) Value() T { return l.handle.val }

// Release unpins the generation reference at most once.
func (l *PinnedLease[T]) Release() {
	if l == nil || l.handle == nil {
		return
	}
	l.once.Do(l.handle.decRef)
}

// Options configures an EpochPool instance.
type Options struct {
	Slot         string
	Scope        string
	DrainTimeout time.Duration
	Now          func() time.Time
}

// EpochPool manages lock-free atomic pointer swaps, reference-counted draining of
// superseded generations, unified SlotStatus telemetry, and quiescent shutdown.
type EpochPool[T any] struct {
	slot         string
	scope        string
	drainTimeout time.Duration
	now          func() time.Time

	active    atomic.Pointer[Handle[T]]
	closed    atomic.Bool
	quiescing atomic.Bool

	mu            sync.RWMutex
	nextGen       uint64
	draining      map[uint64]*Handle[T]
	lastSwapError string
	lastSwapAt    int64

	drainWG  sync.WaitGroup
	stopCh   chan struct{}
	stopOnce sync.Once
}

// New constructs an empty EpochPool without performing I/O or spawning goroutines.
func New[T any](opts Options) *EpochPool[T] {
	timeout := opts.DrainTimeout
	if timeout <= 0 {
		timeout = defaultDrainTimeout
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &EpochPool[T]{
		slot:         opts.Slot,
		scope:        opts.Scope,
		drainTimeout: timeout,
		now:          nowFn,
		draining:     make(map[uint64]*Handle[T]),
		stopCh:       make(chan struct{}),
	}
}

// Acquire pins the currently active generation in O(1) lock-free time.
func (p *EpochPool[T]) Acquire() (*PinnedLease[T], error) {
	for {
		if p.closed.Load() {
			return nil, ErrClosed
		}
		h := p.active.Load()
		if h == nil {
			return nil, ErrNotInitialized
		}
		if h.tryAcquire() {
			return &PinnedLease[T]{handle: h}, nil
		}
		runtime.Gosched()
	}
}

// Peek returns the active resource and its fingerprint without pinning a reference.
func (p *EpochPool[T]) Peek() (val T, fingerprint string, ok bool) {
	h := p.active.Load()
	if h == nil || p.closed.Load() {
		var zero T
		return zero, "", false
	}
	return h.val, h.fingerprint, true
}

// MatchesFingerprint reports whether the active generation already matches fp.
func (p *EpochPool[T]) MatchesFingerprint(fp string) bool {
	h := p.active.Load()
	return h != nil && !p.closed.Load() && h.fingerprint == fp
}

// Quiescing reports whether the pool is shutting down or closed.
func (p *EpochPool[T]) Quiescing() bool {
	return p.quiescing.Load() || p.closed.Load()
}

// Swap atomically installs a newly pre-warmed resource generation and drains the
// previous generation asynchronously once its in-flight leases drop to zero.
func (p *EpochPool[T]) Swap(storeID, driver, fingerprint string, val T, closeFn func(context.Context) error) (uint64, error) {
	p.mu.Lock()
	if p.quiescing.Load() || p.closed.Load() {
		p.mu.Unlock()
		if closeFn != nil {
			_ = closeFn(context.Background())
		}
		return 0, ErrClosed
	}
	p.nextGen++
	genID := p.nextGen
	p.lastSwapError = ""
	p.lastSwapAt = p.now().UnixMilli()
	next := newGeneration(genID, storeID, driver, fingerprint, val, closeFn)
	prev := p.active.Swap(next)
	p.mu.Unlock()

	if prev != nil {
		p.scheduleDrain(prev)
	}
	return genID, nil
}

// RecordSwapError records a failed candidate preparation while keeping the current generation live.
func (p *EpochPool[T]) RecordSwapError(err error) {
	if err == nil {
		return
	}
	p.mu.Lock()
	p.lastSwapError = err.Error()
	p.lastSwapAt = p.now().UnixMilli()
	p.mu.Unlock()
}

// Status returns the live storage.SlotStatus snapshot for admin topology introspection.
func (p *EpochPool[T]) Status(fallbackDriver string) storage.SlotStatus {
	cur := p.active.Load()
	p.mu.RLock()
	st := storage.SlotStatus{
		Slot:                p.slot,
		Scope:               p.scope,
		DrainingGenerations: len(p.draining),
		LastSwapError:       p.lastSwapError,
		LastSwapAt:          p.lastSwapAt,
	}
	p.mu.RUnlock()
	if cur != nil {
		st.StoreID = cur.storeID
		st.Driver = cur.driver
		st.ActiveGeneration = cur.gen
	} else {
		st.Driver = fallbackDriver
	}
	return st
}

func (p *EpochPool[T]) scheduleDrain(old *Handle[T]) {
	old.startDrain()
	if old.refs.Load() == 0 {
		ctx, cancel := context.WithTimeout(context.Background(), p.drainTimeout)
		defer cancel()
		_ = old.closeResource(ctx)
		return
	}

	p.mu.Lock()
	if p.closed.Load() {
		p.mu.Unlock()
		return
	}
	p.draining[old.gen] = old
	p.mu.Unlock()

	p.drainWG.Add(1)
	go func() {
		defer p.drainWG.Done()
		timer := time.NewTimer(p.drainTimeout)
		defer timer.Stop()
		select {
		case <-old.doneCh:
		case <-p.stopCh:
		case <-timer.C:
		}
		ctx, cancel := context.WithTimeout(context.Background(), p.drainTimeout)
		defer cancel()
		_ = old.closeResource(ctx)
		p.mu.Lock()
		delete(p.draining, old.gen)
		p.mu.Unlock()
	}()
}

// Quiesce stops new acquisitions and waits for all in-flight operations to drain.
func (p *EpochPool[T]) Quiesce(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	p.quiescing.Store(true)

	p.mu.Lock()
	p.closed.Store(true)
	gens := p.snapshotGenerationsLocked()
	p.mu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}

	var errs []error
	for _, g := range gens {
		select {
		case <-g.doneCh:
		case <-ctx.Done():
			errs = append(errs, ctx.Err())
		}
	}
	if err := p.waitDrainWorkers(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and closes every active and draining resource generation.
func (p *EpochPool[T]) Close(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	p.quiescing.Store(true)

	p.mu.Lock()
	p.closed.Store(true)
	gens := p.snapshotGenerationsLocked()
	p.active.Store(nil)
	clear(p.draining)
	p.mu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}
	p.stopOnce.Do(func() { close(p.stopCh) })

	for _, g := range gens {
		select {
		case <-g.doneCh:
		case <-ctx.Done():
		}
	}
	_ = p.waitDrainWorkers(ctx)

	var errs []error
	for _, g := range gens {
		if err := g.closeResource(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (p *EpochPool[T]) snapshotGenerationsLocked() []*Handle[T] {
	var gens []*Handle[T]
	if cur := p.active.Load(); cur != nil {
		gens = append(gens, cur)
	}
	for _, g := range p.draining {
		gens = append(gens, g)
	}
	return gens
}

func (p *EpochPool[T]) waitDrainWorkers(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		p.drainWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
