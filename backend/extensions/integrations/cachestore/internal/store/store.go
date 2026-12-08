package store

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/reina0721/dokidoki/backend/contracts/infra/cache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	defaultSwapTimeout  = 10 * time.Second
	defaultDrainTimeout = 15 * time.Second
	defaultMemStoreID   = "memory-default"
	envRedisStoreID     = "env-redis"
)

var (
	ErrNotInitialized = errors.New("cachestore: store not initialized")
	ErrClosed         = errors.New("cachestore: store closed")
	ErrInvalidTTL     = errors.New("cachestore: ttl must not be negative")
)

var _ cache.RemoteStore = (*Store)(nil)

type cacheGen struct {
	gen         uint64
	storeID     string
	driver      string
	fingerprint string
	isMemory    bool
	keyPrefix   string
	mem         *memStore
	client      *redis.Client

	refs      atomic.Int64
	draining  atomic.Bool
	doneCh    chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

func newCacheGen(gen uint64, storeID, driver, fp, keyPrefix string, mem *memStore, client *redis.Client) *cacheGen {
	return &cacheGen{
		gen:         gen,
		storeID:     storeID,
		driver:      driver,
		fingerprint: fp,
		isMemory:    client == nil,
		keyPrefix:   keyPrefix,
		mem:         mem,
		client:      client,
		doneCh:      make(chan struct{}),
	}
}

func (g *cacheGen) acquire() bool {
	if g == nil || g.draining.Load() {
		return false
	}
	g.refs.Add(1)
	if g.draining.Load() {
		g.release()
		return false
	}
	return true
}

func (g *cacheGen) release() {
	if g == nil {
		return
	}
	if g.refs.Add(-1) == 0 && g.draining.Load() {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *cacheGen) startDrain() {
	if g == nil {
		return
	}
	g.draining.Store(true)
	if g.refs.Load() == 0 {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *cacheGen) closeBackend() error {
	if g == nil {
		return nil
	}
	g.closeOnce.Do(func() {
		var errs []error
		if g.client != nil {
			errs = append(errs, g.client.Close())
		}
		if g.mem != nil {
			errs = append(errs, g.mem.Close())
		}
		g.closeErr = errors.Join(errs...)
	})
	return g.closeErr
}

// Store implements cache.RemoteStore with zero-config in-process memory defaults
// and live topology-driven hot-swapping between memory and Redis/Valkey.
type Store struct {
	cfg      Settings
	gate     dependency.Gate
	topology storage.Router

	active    atomic.Pointer[cacheGen]
	closed    atomic.Bool
	quiescing atomic.Bool

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()

	statusMu      sync.RWMutex
	nextGen       uint64
	draining      map[uint64]*cacheGen
	lastSwapError string
	lastSwapAt    int64

	drainWG  sync.WaitGroup
	stopCh   chan struct{}
	stopOnce sync.Once
}

// New constructs a Store without performing network I/O.
func New(cfg Settings, gate dependency.Gate) *Store {
	return NewWithTopology(cfg, gate, nil)
}

// NewWithTopology constructs a topology-aware Store without performing network I/O.
func NewWithTopology(cfg Settings, gate dependency.Gate, topology storage.Router) *Store {
	swapCtx, swapCancel := context.WithCancel(context.Background())
	return &Store{
		cfg:        cfg,
		gate:       gate,
		topology:   topology,
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
		draining:   map[uint64]*cacheGen{},
		stopCh:     make(chan struct{}),
	}
}

// Enabled reports whether a remote Redis/Valkey cache backend is currently active or configured.
func (s *Store) Enabled() bool {
	if g := s.active.Load(); g != nil {
		return !g.isMemory
	}
	return s.cfg.Addr != ""
}

// QualifyKey applies the configured key prefix to key.
func (s *Store) QualifyKey(key string) string {
	return qualifyWithPrefix(s.cfg.KeyPrefix, key)
}

func qualifyWithPrefix(prefix, key string) string {
	if key == "" || prefix == "" {
		return key
	}
	if strings.HasSuffix(prefix, ":") || strings.HasSuffix(prefix, ".") || strings.HasSuffix(prefix, "/") {
		return prefix + key
	}
	return prefix + ":" + key
}

// Open initializes the active cache generation from storage.topology (or static env / zero-config memory)
// and subscribes to live RoleCache topology changes (preferring pre-publication SubscribePrepare).
func (s *Store) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.closed.Load() || s.quiescing.Load() {
		return ErrClosed
	}

	var (
		ep     storage.Endpoint
		hasTop bool
		unsub  func()
	)
	if s.topology != nil {
		if pr, ok := s.topology.(storage.PreparingRouter); ok {
			top, u, err := pr.SubscribePrepare(s.prepareTopology)
			if err != nil {
				return err
			}
			unsub = u
			ep, hasTop = top.ResolveRole(storage.RoleCache)
		} else {
			ep, hasTop = s.topology.ResolveRole(storage.RoleCache)
		}
	}
	if err := s.applyTarget(ctx, ep, hasTop); err != nil {
		if unsub != nil {
			unsub()
		}
		return err
	}

	if s.topology != nil {
		if unsub == nil {
			unsub = s.topology.Subscribe(s.onTopologyChanged)
		}
		s.unsubMu.Lock()
		if s.closed.Load() || s.quiescing.Load() {
			s.unsubMu.Unlock()
			unsub()
		} else {
			s.unsub = unsub
			s.unsubMu.Unlock()
		}
	}
	return nil
}

// Quiesce unsubscribes from topology updates, stops new admission, and drains in-flight calls.
func (s *Store) Quiesce(ctx context.Context) error {
	s.quiescing.Store(true)
	s.unsubscribe()
	s.swapCancel()

	s.swapMu.Lock()
	s.closed.Store(true)
	gens := s.snapshotGenerationsLocked()
	s.swapMu.Unlock()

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
	if err := s.waitDrainWorkers(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and releases every active and draining client pool.
func (s *Store) Close() error {
	s.quiescing.Store(true)
	s.unsubscribe()
	s.swapCancel()

	s.swapMu.Lock()
	s.closed.Store(true)
	gens := s.snapshotGenerationsLocked()
	s.active.Store(nil)
	s.statusMu.Lock()
	clear(s.draining)
	s.statusMu.Unlock()
	s.swapMu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}
	s.stopOnce.Do(func() { close(s.stopCh) })

	for _, g := range gens {
		<-g.doneCh
	}
	s.drainWG.Wait()

	var errs []error
	for _, g := range gens {
		if err := g.closeBackend(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SlotStatuses reports live generation and draining state for RoleCache.
func (s *Store) SlotStatuses() []storage.SlotStatus {
	cur := s.active.Load()
	s.statusMu.RLock()
	st := storage.SlotStatus{
		Slot:                storage.RoleCache,
		Scope:               "cachestore",
		DrainingGenerations: len(s.draining),
		LastSwapError:       s.lastSwapError,
		LastSwapAt:          s.lastSwapAt,
	}
	s.statusMu.RUnlock()
	if cur != nil {
		st.StoreID = cur.storeID
		st.Driver = cur.driver
		st.ActiveGeneration = cur.gen
	} else {
		st.Driver = DriverMemory
		if s.cfg.Addr != "" {
			st.Driver = DriverRedis
		}
	}
	return []storage.SlotStatus{st}
}

func (s *Store) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if s.quiescing.Load() || s.closed.Load() {
		return storage.PreparedTopology{}, ErrClosed
	}
	ep, ok := top.ResolveRole(storage.RoleCache)
	target, err := s.resolveTarget(ep, ok)
	if err != nil {
		s.recordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	fp := targetFingerprint(target)
	if cur := s.active.Load(); cur != nil && cur.fingerprint == fp {
		return storage.PreparedTopology{}, nil
	}

	var (
		mem    *memStore
		client *redis.Client
	)
	if target.isMemory {
		mem = newMemStore(defaultMemMaxEntries)
	} else {
		client = redis.NewClient(target.redisOpts)
		callCtx, finish, gateErr := dependency.Begin(ctx, s.gate)
		if gateErr != nil {
			s.recordSwapError(gateErr)
			return storage.PreparedTopology{}, errors.Join(gateErr, client.Close())
		}
		pingErr := client.Ping(callCtx).Err()
		finish(pingErr != nil && !errors.Is(pingErr, context.Canceled))
		if pingErr != nil {
			wrapped := fmt.Errorf("cachestore ping: %w", pingErr)
			s.recordSwapError(wrapped)
			return storage.PreparedTopology{}, errors.Join(wrapped, client.Close())
		}
	}

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			s.swapMu.Lock()
			defer s.swapMu.Unlock()
			if s.quiescing.Load() || s.closed.Load() {
				return
			}
			s.statusMu.Lock()
			s.nextGen++
			genID := s.nextGen
			s.lastSwapError = ""
			s.lastSwapAt = time.Now().UnixMilli()
			s.statusMu.Unlock()

			next := newCacheGen(genID, target.storeID, target.driver, fp, target.keyPrefix, mem, client)
			prev := s.active.Swap(next)
			committed.Store(true)
			if prev != nil {
				s.scheduleDrain(prev)
			}
		},
		Release: func() {
			if !committed.Load() {
				if client != nil {
					_ = client.Close() // Aborted candidate topology; release warmed Redis client.
				}
				if mem != nil {
					_ = mem.Close() // Aborted candidate topology; release warmed memory cache.
				}
			}
		},
	}, nil
}

func (s *Store) onTopologyChanged(top storage.Topology) {
	if s.quiescing.Load() || s.closed.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(s.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RoleCache)
	_ = s.applyTarget(ctx, ep, ok) // Swap failures are recorded in SlotStatus while preserving the active generation.
}

func (s *Store) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool) error {
	s.swapMu.Lock()
	defer s.swapMu.Unlock()
	if s.quiescing.Load() || s.closed.Load() {
		return ErrClosed
	}

	target, err := s.resolveTarget(ep, fromTopology)
	if err != nil {
		s.recordSwapError(err)
		return err
	}
	fp := targetFingerprint(target)
	if cur := s.active.Load(); cur != nil && cur.fingerprint == fp {
		return nil
	}

	var (
		mem    *memStore
		client *redis.Client
	)
	if target.isMemory {
		mem = newMemStore(defaultMemMaxEntries)
	} else {
		client = redis.NewClient(target.redisOpts)
		callCtx, finish, gateErr := dependency.Begin(ctx, s.gate)
		if gateErr != nil {
			s.recordSwapError(gateErr)
			return errors.Join(gateErr, client.Close())
		}
		pingErr := client.Ping(callCtx).Err()
		finish(pingErr != nil && !errors.Is(pingErr, context.Canceled))
		if pingErr != nil {
			wrapped := fmt.Errorf("cachestore ping: %w", pingErr)
			s.recordSwapError(wrapped)
			return errors.Join(wrapped, client.Close())
		}
	}

	s.statusMu.Lock()
	s.nextGen++
	genID := s.nextGen
	s.lastSwapError = ""
	s.lastSwapAt = time.Now().UnixMilli()
	s.statusMu.Unlock()

	next := newCacheGen(genID, target.storeID, target.driver, fp, target.keyPrefix, mem, client)
	prev := s.active.Swap(next)
	if prev != nil {
		s.scheduleDrain(prev)
	}
	return nil
}

func (s *Store) resolveTarget(ep storage.Endpoint, fromTopology bool) (resolvedTarget, error) {
	if fromTopology {
		return resolveEndpointTarget(ep, s.cfg)
	}
	if s.cfg.Addr != "" {
		return resolvedTarget{
			storeID:  envRedisStoreID,
			driver:   DriverRedis,
			isMemory: false,
			redisOpts: &redis.Options{
				Addr:     s.cfg.Addr,
				Password: s.cfg.Password,
				DB:       s.cfg.DB,
			},
			keyPrefix: s.cfg.KeyPrefix,
			addrLabel: s.cfg.Addr,
		}, nil
	}
	return resolvedTarget{
		storeID:   defaultMemStoreID,
		driver:    DriverMemory,
		isMemory:  true,
		keyPrefix: s.cfg.KeyPrefix,
	}, nil
}

func targetFingerprint(t resolvedTarget) string {
	if t.isMemory {
		return strings.Join([]string{t.storeID, t.driver, "mem", t.keyPrefix}, "\x00")
	}
	return strings.Join([]string{
		t.storeID,
		t.driver,
		t.redisOpts.Addr,
		t.redisOpts.Username,
		t.redisOpts.Password,
		strconv.Itoa(t.redisOpts.DB),
		t.keyPrefix,
	}, "\x00")
}

func (s *Store) scheduleDrain(old *cacheGen) {
	old.startDrain()
	if old.refs.Load() == 0 {
		_ = old.closeBackend() // Drained generation has zero active callers; close immediately.
		return
	}
	s.statusMu.Lock()
	s.draining[old.gen] = old
	s.statusMu.Unlock()

	s.drainWG.Add(1)
	go func() {
		defer s.drainWG.Done()
		timer := time.NewTimer(defaultDrainTimeout)
		defer timer.Stop()
		select {
		case <-old.doneCh:
		case <-s.stopCh:
		case <-timer.C:
		}
		_ = old.closeBackend() // Generation drain completed or timed out; close client/memory backend.
		s.statusMu.Lock()
		delete(s.draining, old.gen)
		s.statusMu.Unlock()
	}()
}

func (s *Store) snapshotGenerationsLocked() []*cacheGen {
	var gens []*cacheGen
	if cur := s.active.Load(); cur != nil {
		gens = append(gens, cur)
	}
	s.statusMu.RLock()
	for _, g := range s.draining {
		gens = append(gens, g)
	}
	s.statusMu.RUnlock()
	return gens
}

func (s *Store) waitDrainWorkers(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		s.drainWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Store) unsubscribe() {
	s.unsubMu.Lock()
	fn := s.unsub
	s.unsub = nil
	s.unsubMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (s *Store) recordSwapError(err error) {
	s.statusMu.Lock()
	s.lastSwapError = err.Error()
	s.lastSwapAt = time.Now().UnixMilli()
	s.statusMu.Unlock()
}

func (s *Store) acquire() (*cacheGen, error) {
	for {
		if s.closed.Load() {
			return nil, ErrClosed
		}
		g := s.active.Load()
		if g == nil {
			return nil, ErrNotInitialized
		}
		if g.acquire() {
			return g, nil
		}
		runtime.Gosched()
	}
}

// Get retrieves key from the active cache generation (in-process memory or Redis/Valkey).
func (s *Store) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if key == "" {
		return nil, false, nil
	}
	g, err := s.acquire()
	if err != nil {
		return nil, false, err
	}
	defer g.release()

	qualified := qualifyWithPrefix(g.keyPrefix, key)
	if g.isMemory {
		return g.mem.Get(ctx, qualified)
	}

	callCtx, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return nil, false, err
	}
	val, getErr := g.client.Get(callCtx, qualified).Bytes()
	if errors.Is(getErr, redis.Nil) {
		finish(false)
		return nil, false, nil
	}
	finish(getErr != nil && !errors.Is(getErr, context.Canceled))
	if getErr != nil {
		return nil, false, getErr
	}
	return val, true, nil
}

// Set writes key/value with ttl to the active cache generation.
func (s *Store) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if key == "" {
		return nil
	}
	if ttl < 0 {
		return ErrInvalidTTL
	}
	g, err := s.acquire()
	if err != nil {
		return err
	}
	defer g.release()

	qualified := qualifyWithPrefix(g.keyPrefix, key)
	if g.isMemory {
		return g.mem.Set(ctx, qualified, value, ttl)
	}

	callCtx, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return err
	}
	setErr := g.client.Set(callCtx, qualified, value, ttl).Err()
	finish(setErr != nil && !errors.Is(setErr, context.Canceled))
	return setErr
}

// Delete removes one or more keys from the active cache generation.
func (s *Store) Delete(ctx context.Context, keys ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	g, err := s.acquire()
	if err != nil {
		return err
	}
	defer g.release()

	qualified := make([]string, 0, len(keys))
	for _, k := range keys {
		if k != "" {
			qualified = append(qualified, qualifyWithPrefix(g.keyPrefix, k))
		}
	}
	if len(qualified) == 0 {
		return nil
	}
	if g.isMemory {
		return g.mem.Delete(ctx, qualified...)
	}

	callCtx, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return err
	}
	delErr := g.client.Del(callCtx, qualified...).Err()
	finish(delErr != nil && !errors.Is(delErr, context.Canceled))
	return delErr
}
