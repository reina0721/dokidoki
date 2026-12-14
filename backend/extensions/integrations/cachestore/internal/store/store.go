package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/reina0721/dokidoki/backend/contracts/infra/cache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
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

type cacheBackend struct {
	isMemory  bool
	keyPrefix string
	mem       *memStore
	client    *redis.Client
}

func (b *cacheBackend) close(context.Context) error {
	if b == nil {
		return nil
	}
	var errs []error
	if b.client != nil {
		errs = append(errs, b.client.Close())
	}
	if b.mem != nil {
		errs = append(errs, b.mem.Close())
	}
	return errors.Join(errs...)
}

// Store implements cache.RemoteStore with zero-config W-TinyLFU memory defaults
// and live topology-driven hot-swapping between memory and Redis/Valkey via pool.EpochPool.
type Store struct {
	cfg      Settings
	gate     dependency.Gate
	topology storage.Router

	pool *pool.EpochPool[*cacheBackend]

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()
}

// New constructs a Store without performing network I/O.
func New(cfg Settings, gate dependency.Gate) *Store {
	return NewWithTopology(cfg, gate, nil)
}

// NewWithTopology constructs a topology-aware Store without performing network I/O.
func NewWithTopology(cfg Settings, gate dependency.Gate, topology storage.Router) *Store {
	swapCtx, swapCancel := context.WithCancel(context.Background())
	return &Store{
		cfg:      cfg,
		gate:     gate,
		topology: topology,
		pool: pool.New[*cacheBackend](pool.Options{
			Slot:         storage.RoleCache,
			Scope:        "cachestore",
			DrainTimeout: defaultDrainTimeout,
		}),
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
	}
}

// Enabled reports whether a remote Redis/Valkey cache backend is currently active or configured.
func (s *Store) Enabled() bool {
	if cur, _, ok := s.pool.Peek(); ok && cur != nil {
		return !cur.isMemory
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
// and subscribes to live RoleCache topology changes.
func (s *Store) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.pool.Quiescing() {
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
		if s.pool.Quiescing() {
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
	s.unsubscribe()
	s.swapCancel()
	return s.pool.Quiesce(ctx)
}

// Close ensures quiescence and releases every active and draining client pool.
func (s *Store) Close() error {
	s.unsubscribe()
	s.swapCancel()
	return s.pool.Close(context.Background())
}

// SlotStatuses reports live generation and draining state for RoleCache.
func (s *Store) SlotStatuses() []storage.SlotStatus {
	fallback := DriverMemory
	if s.cfg.Addr != "" {
		fallback = DriverRedis
	}
	return []storage.SlotStatus{s.pool.Status(fallback)}
}

func (s *Store) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if s.pool.Quiescing() {
		return storage.PreparedTopology{}, ErrClosed
	}
	ep, ok := top.ResolveRole(storage.RoleCache)
	target, err := s.resolveTarget(ep, ok)
	if err != nil {
		s.pool.RecordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	fp := targetFingerprint(target)
	if s.pool.MatchesFingerprint(fp) {
		return storage.PreparedTopology{}, nil
	}

	backend, err := s.warmBackend(ctx, target)
	if err != nil {
		s.pool.RecordSwapError(err)
		return storage.PreparedTopology{}, err
	}

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			s.swapMu.Lock()
			defer s.swapMu.Unlock()
			if s.pool.Quiescing() {
				return
			}
			if _, swapErr := s.pool.Swap(target.storeID, target.driver, fp, backend, backend.close); swapErr == nil {
				committed.Store(true)
			}
		},
		Release: func() {
			if !committed.Load() {
				// Release uncommitted candidate generation on aborted prepare.
				_ = backend.close(context.Background())
			}
		},
	}, nil
}

func (s *Store) onTopologyChanged(top storage.Topology) {
	if s.pool.Quiescing() {
		return
	}
	ctx, cancel := context.WithTimeout(s.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RoleCache)
	// Swap errors are already recorded on s.pool via RecordSwapError inside applyTarget.
	_ = s.applyTarget(ctx, ep, ok)
}

func (s *Store) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool) error {
	s.swapMu.Lock()
	defer s.swapMu.Unlock()
	if s.pool.Quiescing() {
		return ErrClosed
	}

	target, err := s.resolveTarget(ep, fromTopology)
	if err != nil {
		s.pool.RecordSwapError(err)
		return err
	}
	fp := targetFingerprint(target)
	if s.pool.MatchesFingerprint(fp) {
		return nil
	}

	backend, err := s.warmBackend(ctx, target)
	if err != nil {
		s.pool.RecordSwapError(err)
		return err
	}
	_, err = s.pool.Swap(target.storeID, target.driver, fp, backend, backend.close)
	return err
}

func (s *Store) warmBackend(ctx context.Context, target resolvedTarget) (*cacheBackend, error) {
	if target.isMemory {
		return &cacheBackend{
			isMemory:  true,
			keyPrefix: target.keyPrefix,
			mem:       newMemStore(defaultMemMaxEntries),
		}, nil
	}
	client := redis.NewClient(target.redisOpts)
	callCtx, finish, gateErr := dependency.Begin(ctx, s.gate)
	if gateErr != nil {
		return nil, errors.Join(gateErr, client.Close())
	}
	pingErr := client.Ping(callCtx).Err()
	finish(pingErr != nil && !errors.Is(pingErr, context.Canceled))
	if pingErr != nil {
		return nil, errors.Join(fmt.Errorf("cachestore ping: %w", pingErr), client.Close())
	}
	return &cacheBackend{
		isMemory:  false,
		keyPrefix: target.keyPrefix,
		client:    client,
	}, nil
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
		t.tlsDigest,
	}, "\x00")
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

func (s *Store) acquire() (*pool.PinnedLease[*cacheBackend], error) {
	lease, err := s.pool.Acquire()
	if err != nil {
		if errors.Is(err, pool.ErrNotInitialized) {
			return nil, ErrNotInitialized
		}
		return nil, ErrClosed
	}
	return lease, nil
}

// Get retrieves key from the active cache generation (in-process W-TinyLFU or Redis/Valkey).
func (s *Store) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if key == "" {
		return nil, false, nil
	}
	lease, err := s.acquire()
	if err != nil {
		return nil, false, err
	}
	defer lease.Release()
	g := lease.Value()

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
	lease, err := s.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	g := lease.Value()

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
	lease, err := s.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	g := lease.Value()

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
