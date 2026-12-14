package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const rateLimitLuaScript = `
-- Atomic single-key sliding-window weighted counter rate limiter (zero client clock skew).
-- KEYS[1]: rate-limit hash bucket key
-- ARGV[1]: limit (integer >= 1)
-- ARGV[2]: window_ms (integer >= 1)
-- Returns: {allowed (1 or 0), retry_after_ms (integer >= 0)}
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window_ms = tonumber(ARGV[2])
if not limit or not window_ms or limit < 1 or window_ms < 1 then
	return redis.error_reply("ERR invalid rate limit arguments")
end
local tm = redis.call("TIME")
local now_ms = tonumber(tm[1]) * 1000 + math.floor(tonumber(tm[2]) / 1000)
local win = math.floor(now_ms / window_ms)
local elapsed = now_ms - (win * window_ms)
local vals = redis.call("HMGET", key, "w", "c", "p")
local last_win = tonumber(vals[1])
local curr = tonumber(vals[2]) or 0
local prev = tonumber(vals[3]) or 0
if last_win ~= win then
	if last_win == win - 1 then
		prev = curr
	else
		prev = 0
	end
	curr = 0
end
local weight = (window_ms - elapsed) / window_ms
local effective = curr + (prev * weight)
if effective >= limit then
	local retry_ms = window_ms - elapsed
	if prev > 0 and curr < limit then
		local needed = window_ms - math.floor(((limit - curr) * window_ms) / prev) - elapsed + 1
		if needed > 0 and needed < retry_ms then
			retry_ms = needed
		end
	end
	if retry_ms < 1 then
		retry_ms = 1
	end
	return {0, retry_ms}
end
curr = curr + 1
redis.call("HSET", key, "w", win, "c", curr, "p", prev)
redis.call("PEXPIRE", key, window_ms * 2)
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

type rateBackend struct {
	isMemory  bool
	keyPrefix string
	mem       *memLimiter
	client    *redis.Client
}

func (b *rateBackend) close(context.Context) error {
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

// Store implements admission.DistributedStore with a zero-config in-process
// sliding-window limiter default and live topology-driven hot-swapping to Redis/Valkey
// via contracts/infra/pool.EpochPool (resolving storage.RoleRateLimit -> storage.RoleCache).
type Store struct {
	cfg      Settings
	gate     dependency.Gate
	topology storage.Router
	script   *redis.Script

	pool *pool.EpochPool[*rateBackend]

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
		script:   redis.NewScript(rateLimitLuaScript),
		pool: pool.New[*rateBackend](pool.Options{
			Slot:         storage.RoleRateLimit,
			Scope:        "ratestore",
			DrainTimeout: defaultDrainTimeout,
		}),
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
	}
}

// ScriptSource returns the Lua source executed for atomic sliding-window quota checks.
func ScriptSource() string {
	return rateLimitLuaScript
}

// ScriptHash returns the SHA-1 digest computed for the Lua script.
func (s *Store) ScriptHash() string {
	return s.script.Hash()
}

// Enabled reports whether a remote Redis/Valkey rate-limit backend is active or configured.
func (s *Store) Enabled() bool {
	if cur, _, ok := s.pool.Peek(); ok && cur != nil {
		return !cur.isMemory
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

func resolveRateLimitEndpointFromTopology(top storage.Topology) (storage.Endpoint, bool) {
	if ep, ok := top.ResolveRole(storage.RoleRateLimit); ok {
		return ep, true
	}
	return top.ResolveRole(storage.RoleCache)
}

func resolveRateLimitEndpointFromRouter(r storage.Router) (storage.Endpoint, bool) {
	if ep, ok := r.ResolveRole(storage.RoleRateLimit); ok {
		return ep, true
	}
	return r.ResolveRole(storage.RoleCache)
}

// Open activates the initial rate-limit generation from storage.topology (RoleRateLimit -> RoleCache)
// and subscribes to live topology updates.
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
			ep, hasTop = resolveRateLimitEndpointFromTopology(top)
		} else {
			ep, hasTop = resolveRateLimitEndpointFromRouter(s.topology)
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

// Quiesce unsubscribes from topology updates, stops admission, and drains in-flight calls.
func (s *Store) Quiesce(ctx context.Context) error {
	s.unsubscribe()
	s.swapCancel()
	return s.pool.Quiesce(ctx)
}

// Close ensures quiescence and releases all underlying client pools.
func (s *Store) Close() error {
	s.unsubscribe()
	s.swapCancel()
	return s.pool.Close(context.Background())
}

// SlotStatuses reports live active generation and draining state for ratestore.
func (s *Store) SlotStatuses() []storage.SlotStatus {
	fallback := DriverMemory
	if s.cfg.Addr != "" {
		fallback = DriverRedis
	}
	return []storage.SlotStatus{s.pool.Status(fallback)}
}

type resolvedTarget struct {
	storeID   string
	driver    string
	isMemory  bool
	redisOpts *redis.Options
	keyPrefix string
	tlsDigest string
}

func (s *Store) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if s.pool.Quiescing() {
		return storage.PreparedTopology{}, ErrClosed
	}
	ep, ok := resolveRateLimitEndpointFromTopology(top)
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
	ep, ok := resolveRateLimitEndpointFromTopology(top)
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

func (s *Store) warmBackend(ctx context.Context, target resolvedTarget) (*rateBackend, error) {
	if target.isMemory {
		return &rateBackend{
			isMemory:  true,
			keyPrefix: target.keyPrefix,
			mem:       newMemLimiter(defaultLimiterMaxKeys),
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
		return nil, errors.Join(fmt.Errorf("ratestore ping: %w", pingErr), client.Close())
	}
	return &rateBackend{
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
		opts, tlsDigest, err := buildRedisOptions(ep, base)
		if err != nil {
			return resolvedTarget{}, err
		}
		return resolvedTarget{
			storeID:   storeID,
			driver:    driver,
			isMemory:  false,
			redisOpts: opts,
			keyPrefix: prefix,
			tlsDigest: tlsDigest,
		}, nil
	default:
		return resolvedTarget{}, fmt.Errorf("ratestore: unsupported driver %q", ep.Driver)
	}
}

func buildRedisOptions(ep storage.Endpoint, base Settings) (*redis.Options, string, error) {
	rawURI := strings.TrimSpace(ep.URI)
	if rawURI == "" && ep.Options != nil {
		rawURI = strings.TrimSpace(ep.Options["addr"])
	}
	if rawURI == "" {
		rawURI = strings.TrimSpace(base.Addr)
	}
	if rawURI == "" {
		return nil, "", fmt.Errorf("ratestore: missing redis/valkey endpoint address")
	}

	var (
		opts     *redis.Options
		isTLSURI bool
	)
	if strings.Contains(rawURI, "://") {
		normalized := rawURI
		lower := strings.ToLower(normalized)
		switch {
		case strings.HasPrefix(lower, "valkey://"):
			normalized = "redis://" + normalized[len("valkey://"):]
		case strings.HasPrefix(lower, "valkeys://"):
			normalized = "rediss://" + normalized[len("valkeys://"):]
		}
		isTLSURI = strings.HasPrefix(strings.ToLower(normalized), "rediss://")
		parsed, err := redis.ParseURL(normalized)
		if err != nil {
			u, uErr := url.Parse(normalized)
			if uErr != nil || u.Host == "" {
				return nil, "", fmt.Errorf("ratestore: invalid redis uri: %w", err)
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
			return nil, "", fmt.Errorf("ratestore: invalid redis db %q", dbRaw)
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
	mode := storage.ResolveTLSMode(ep)
	if mode == storage.TLSModeDisable {
		opts.TLSConfig = nil
	} else {
		forceTLS := isTLSURI || mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull
		tlsCfg, _, err := storage.BuildClientTLSConfig(ep, opts.Addr, forceTLS)
		if err != nil {
			return nil, "", fmt.Errorf("ratestore: tls config: %w", err)
		}
		if tlsCfg != nil {
			opts.TLSConfig = tlsCfg
		}
	}
	tlsDigest := string(mode) + "|" + ep.TLSCA + "|" + ep.TLSCert + "|" + strconv.FormatBool(opts.TLSConfig != nil)
	return opts, tlsDigest, nil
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

func (s *Store) acquire() (*pool.PinnedLease[*rateBackend], error) {
	lease, err := s.pool.Acquire()
	if err != nil {
		if errors.Is(err, pool.ErrNotInitialized) {
			return nil, ErrNotInitialized
		}
		return nil, ErrClosed
	}
	return lease, nil
}

// Allow executes an atomic sliding-window quota check for bucketKey against the active generation.
func (s *Store) Allow(ctx context.Context, bucketKey string, limit int, window time.Duration) (bool, time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return false, 0, err
	}
	lease, err := s.acquire()
	if err != nil {
		return false, 0, err
	}
	defer lease.Release()
	g := lease.Value()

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
