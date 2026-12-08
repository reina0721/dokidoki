package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const rateLimitLuaScript = `
-- Atomic fixed-window rate limiter with self-healing TTL.
-- KEYS[1]: rate-limit bucket key
-- ARGV[1]: limit (integer >= 1)
-- ARGV[2]: window_ms (integer >= 1)
-- Returns: {allowed (1 or 0), retry_after_ms (integer >= 0)}
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window_ms = tonumber(ARGV[2])
if not limit or not window_ms or limit < 1 or window_ms < 1 then
	return redis.error_reply("ERR invalid rate limit arguments")
end
local current = tonumber(redis.call("GET", key) or "0")
local pttl = redis.call("PTTL", key)
if current > 0 and pttl == -1 then
	redis.call("PEXPIRE", key, window_ms)
	pttl = window_ms
end
if current >= limit then
	if pttl < 1 then
		pttl = window_ms
	end
	return {0, pttl}
end
local next_count = redis.call("INCR", key)
if next_count == 1 or pttl < 0 then
	redis.call("PEXPIRE", key, window_ms)
end
return {1, 0}
`

const (
	DriverMemory        = "memory"
	DriverRedis         = "redis"
	DriverValkey        = "valkey"
	defaultSwapTimeout  = 10 * time.Second
	defaultDrainTimeout = 15 * time.Second
	defaultMemStoreID   = "memory-default"
	envRedisStoreID     = "env-redis"
)

var (
	ErrDisabled        = errors.New("ratestore: disabled")
	ErrNotInitialized  = errors.New("ratestore: store not initialized")
	ErrClosed          = errors.New("ratestore: store closed")
	ErrInvalidArgument = errors.New("ratestore: invalid allow argument")
	ErrMalformedReply  = errors.New("ratestore: malformed script reply")
)

var _ admission.DistributedStore = (*Store)(nil)

type rateGen struct {
	gen         uint64
	storeID     string
	driver      string
	fingerprint string
	isMemory    bool
	keyPrefix   string
	mem         *memLimiter
	client      *redis.Client

	refs      atomic.Int64
	draining  atomic.Bool
	doneCh    chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

func newRateGen(gen uint64, storeID, driver, fp, keyPrefix string, mem *memLimiter, client *redis.Client) *rateGen {
	return &rateGen{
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

func (g *rateGen) acquire() bool {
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

func (g *rateGen) release() {
	if g == nil {
		return
	}
	if g.refs.Add(-1) == 0 && g.draining.Load() {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *rateGen) startDrain() {
	if g == nil {
		return
	}
	g.draining.Store(true)
	if g.refs.Load() == 0 {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *rateGen) closeBackend() error {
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

// Store implements admission.DistributedStore with a zero-config in-process
// sliding-window limiter default and live topology-driven hot-swapping to Redis/Valkey.
type Store struct {
	cfg      Settings
	gate     dependency.Gate
	topology storage.Router
	script   *redis.Script

	active    atomic.Pointer[rateGen]
	closed    atomic.Bool
	quiescing atomic.Bool

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()

	statusMu      sync.RWMutex
	nextGen       uint64
	draining      map[uint64]*rateGen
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
		script:     redis.NewScript(rateLimitLuaScript),
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
		draining:   map[uint64]*rateGen{},
		stopCh:     make(chan struct{}),
	}
}

// ScriptSource returns the Lua source executed for atomic quota checks.
func ScriptSource() string {
	return rateLimitLuaScript
}

// ScriptHash returns the SHA-1 digest computed for the Lua script.
func (s *Store) ScriptHash() string {
	return s.script.Hash()
}

// Enabled reports whether a remote Redis/Valkey rate-limit backend is active or configured.
func (s *Store) Enabled() bool {
	if g := s.active.Load(); g != nil {
		return !g.isMemory
	}
	return s.cfg.Addr != ""
}

// QualifyKey applies the configured key prefix to bucketKey.
func (s *Store) QualifyKey(bucketKey string) string {
	return qualifyWithPrefix(s.cfg.KeyPrefix, bucketKey)
}

func qualifyWithPrefix(prefix, bucketKey string) string {
	if bucketKey == "" || prefix == "" {
		return bucketKey
	}
	if strings.HasSuffix(prefix, ":") || strings.HasSuffix(prefix, ".") || strings.HasSuffix(prefix, "/") {
		return prefix + bucketKey
	}
	return prefix + ":" + bucketKey
}

// BuildAllowArgs validates inputs and computes the qualified key and Lua ARGV slice.
func (s *Store) BuildAllowArgs(bucketKey string, limit int, window time.Duration) (string, []any, error) {
	return buildAllowArgsWithPrefix(s.cfg.KeyPrefix, bucketKey, limit, window)
}

func buildAllowArgsWithPrefix(prefix, bucketKey string, limit int, window time.Duration) (string, []any, error) {
	if strings.TrimSpace(bucketKey) == "" || limit <= 0 || window <= 0 {
		return "", nil, ErrInvalidArgument
	}
	windowMs := window.Milliseconds()
	if windowMs < 1 {
		windowMs = 1
	}
	return qualifyWithPrefix(prefix, bucketKey), []any{limit, windowMs}, nil
}

// ParseScriptReply decodes the {allowed, retryAfterMillis} pair returned by the Lua script.
func ParseScriptReply(raw []any) (bool, time.Duration, error) {
	if len(raw) != 2 {
		return false, 0, fmt.Errorf("%w: expected 2 elements, got %d", ErrMalformedReply, len(raw))
	}
	allowedNum, ok := toInt64(raw[0])
	if !ok || (allowedNum != 0 && allowedNum != 1) {
		return false, 0, fmt.Errorf("%w: invalid allowed flag %v", ErrMalformedReply, raw[0])
	}
	retryMs, ok := toInt64(raw[1])
	if !ok {
		return false, 0, fmt.Errorf("%w: invalid retryAfterMillis %v", ErrMalformedReply, raw[1])
	}
	if allowedNum == 1 {
		return true, 0, nil
	}
	if retryMs < 0 {
		retryMs = 0
	}
	return false, time.Duration(retryMs) * time.Millisecond, nil
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}

// Open activates the initial rate-limit generation from storage.topology (or static env / zero-config
// in-process sliding-window limiter) and subscribes to RoleCache updates (preferring pre-publication SubscribePrepare).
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

// Quiesce unsubscribes from topology updates, stops admission, and drains in-flight calls.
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

// Close ensures quiescence and releases all underlying client pools.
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

// SlotStatuses reports live active generation and draining state for ratestore.
func (s *Store) SlotStatuses() []storage.SlotStatus {
	cur := s.active.Load()
	s.statusMu.RLock()
	st := storage.SlotStatus{
		Slot:                storage.RoleCache,
		Scope:               "ratestore",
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

type resolvedTarget struct {
	storeID   string
	driver    string
	isMemory  bool
	redisOpts *redis.Options
	keyPrefix string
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
		mem    *memLimiter
		client *redis.Client
	)
	if target.isMemory {
		mem = newMemLimiter(defaultLimiterMaxKeys)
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
			wrapped := fmt.Errorf("ratestore ping: %w", pingErr)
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

			next := newRateGen(genID, target.storeID, target.driver, fp, target.keyPrefix, mem, client)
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
					_ = mem.Close() // Aborted candidate topology; release warmed memory limiter.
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
		mem    *memLimiter
		client *redis.Client
	)
	if target.isMemory {
		mem = newMemLimiter(defaultLimiterMaxKeys)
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
			wrapped := fmt.Errorf("ratestore ping: %w", pingErr)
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

	next := newRateGen(genID, target.storeID, target.driver, fp, target.keyPrefix, mem, client)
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
		}, nil
	}
	return resolvedTarget{
		storeID:   defaultMemStoreID,
		driver:    DriverMemory,
		isMemory:  true,
		keyPrefix: s.cfg.KeyPrefix,
	}, nil
}

func resolveEndpointTarget(ep storage.Endpoint, base Settings) (resolvedTarget, error) {
	driver := strings.ToLower(strings.TrimSpace(ep.Driver))
	if driver == "" {
		driver = DriverMemory
	}
	storeID := strings.TrimSpace(ep.ID)
	if storeID == "" {
		storeID = driver
	}
	prefix := base.KeyPrefix
	if ep.Options != nil {
		if v := strings.TrimSpace(ep.Options["keyPrefix"]); v != "" {
			prefix = v
		} else if v := strings.TrimSpace(ep.Options["prefix"]); v != "" {
			prefix = v
		}
	}

	switch driver {
	case DriverMemory, "inmemory":
		return resolvedTarget{
			storeID:   storeID,
			driver:    DriverMemory,
			isMemory:  true,
			keyPrefix: prefix,
		}, nil
	case DriverRedis, DriverValkey:
		opts, err := buildRedisOptions(ep, base)
		if err != nil {
			return resolvedTarget{}, err
		}
		return resolvedTarget{
			storeID:   storeID,
			driver:    driver,
			isMemory:  false,
			redisOpts: opts,
			keyPrefix: prefix,
		}, nil
	default:
		return resolvedTarget{}, fmt.Errorf("ratestore: unsupported driver %q", ep.Driver)
	}
}

func buildRedisOptions(ep storage.Endpoint, base Settings) (*redis.Options, error) {
	rawURI := strings.TrimSpace(ep.URI)
	if rawURI == "" && ep.Options != nil {
		rawURI = strings.TrimSpace(ep.Options["addr"])
	}
	if rawURI == "" {
		rawURI = strings.TrimSpace(base.Addr)
	}
	if rawURI == "" {
		return nil, fmt.Errorf("ratestore: missing redis/valkey endpoint address")
	}

	var opts *redis.Options
	if strings.Contains(rawURI, "://") {
		normalized := rawURI
		lower := strings.ToLower(normalized)
		switch {
		case strings.HasPrefix(lower, "valkey://"):
			normalized = "redis://" + normalized[len("valkey://"):]
		case strings.HasPrefix(lower, "valkeys://"):
			normalized = "rediss://" + normalized[len("valkeys://"):]
		}
		parsed, err := redis.ParseURL(normalized)
		if err != nil {
			u, uErr := url.Parse(normalized)
			if uErr != nil || u.Host == "" {
				return nil, fmt.Errorf("ratestore: invalid redis uri: %w", err)
			}
			parsed = &redis.Options{Addr: u.Host}
		}
		opts = parsed
	} else {
		opts = &redis.Options{
			Addr:     rawURI,
			Password: base.Password,
			DB:       base.DB,
		}
	}

	if ep.Username != "" {
		opts.Username = ep.Username
	}
	if ep.Password != "" {
		opts.Password = ep.Password
	}
	dbRaw := strings.TrimSpace(ep.Database)
	if dbRaw == "" && ep.Options != nil {
		dbRaw = strings.TrimSpace(ep.Options["db"])
	}
	if dbRaw != "" {
		dbNum, err := strconv.Atoi(dbRaw)
		if err != nil || dbNum < 0 {
			return nil, fmt.Errorf("ratestore: invalid redis db %q", dbRaw)
		}
		opts.DB = dbNum
	}
	if ep.MaxPoolSize > 0 {
		opts.PoolSize = int(ep.MaxPoolSize)
	}
	if ep.Timeout != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout)); err == nil && d > 0 {
			opts.DialTimeout = d
			opts.ReadTimeout = d
			opts.WriteTimeout = d
		}
	}
	return opts, nil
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

func (s *Store) scheduleDrain(old *rateGen) {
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
		_ = old.closeBackend() // Generation drain completed or timed out; close client/limiter.
		s.statusMu.Lock()
		delete(s.draining, old.gen)
		s.statusMu.Unlock()
	}()
}

func (s *Store) snapshotGenerationsLocked() []*rateGen {
	var gens []*rateGen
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

func (s *Store) acquire() (*rateGen, error) {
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

// Allow executes an atomic quota check for bucketKey against the active generation
// (in-process sliding window or Redis/Valkey Lua script).
func (s *Store) Allow(ctx context.Context, bucketKey string, limit int, window time.Duration) (bool, time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return false, 0, err
	}
	g, err := s.acquire()
	if err != nil {
		return false, 0, err
	}
	defer g.release()

	qualified, args, err := buildAllowArgsWithPrefix(g.keyPrefix, bucketKey, limit, window)
	if err != nil {
		return false, 0, err
	}
	if g.isMemory {
		allowed, retry := g.mem.Allow(qualified, limit, window)
		return allowed, retry, nil
	}

	callCtx, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return false, 0, err
	}
	raw, runErr := s.script.Run(callCtx, g.client, []string{qualified}, args...).Slice()
	finish(runErr != nil && !errors.Is(runErr, context.Canceled))
	if runErr != nil {
		return false, 0, runErr
	}
	return ParseScriptReply(raw)
}
