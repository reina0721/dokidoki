package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maypok86/otter/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"golang.org/x/sync/singleflight"
)

const (
	coherenceChannel        = "hotcache:coherence"
	coherencePublishTimeout = 1500 * time.Millisecond
)

type coherenceMessage struct {
	OriginNode string `json:"originNode"`
	Op         string `json:"op"` // "delete" | "purge" | "flush_all"
	Namespace  string `json:"namespace,omitempty"`
	Key        string `json:"key,omitempty"`
}

type Settings struct {
	Enabled bool
}

func LoadSettings(ctx context.Context, section config.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	raw, _ := section.Lookup("HOTCACHE_ENABLED")
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "true", "1", "yes", "on":
		return Settings{Enabled: true}, nil
	case "false", "0", "no", "off":
		return Settings{Enabled: false}, nil
	default:
		return Settings{}, &config.FieldError{Field: "HOTCACHE_ENABLED"}
	}
}

type Factory struct {
	nodeID     string
	envEnabled atomic.Bool
	polEnabled atomic.Bool
	now        func() time.Time
	observer   telemetry.Observer
	counter    telemetry.Counter
	registrar  telemetry.ReadCacheRegistrar
	rootCtx    context.Context
	rootCancel context.CancelFunc

	mu            sync.Mutex
	closed        bool
	policy        quota.CachePolicy
	namespaces    []*namespace
	broker        realtime.Broker
	brokerUnsub   func()
	topologyUnsub func()
	topologySig   string
	wg            sync.WaitGroup
}

func newFactoryNodeID() string {
	var raw [8]byte
	_, _ = rand.Read(raw[:]) // crypto/rand.Read never fails on supported Go platforms.
	return hex.EncodeToString(raw[:])
}

func NewFactory(cfg Settings, clk clock.Source, obs telemetry.Observer) *Factory {
	now := time.Now
	if clk != nil {
		now = clk.Now
	}
	var counter telemetry.Counter
	var registrar telemetry.ReadCacheRegistrar
	if obs != nil {
		if c, ok := obs.(telemetry.Counter); ok {
			counter = c
		}
		if r, ok := obs.(telemetry.ReadCacheRegistrar); ok {
			registrar = r
		}
	}
	rootCtx, rootCancel := context.WithCancel(context.Background())
	f := &Factory{
		nodeID:     newFactoryNodeID(),
		now:        now,
		observer:   obs,
		counter:    counter,
		registrar:  registrar,
		rootCtx:    rootCtx,
		rootCancel: rootCancel,
		policy:     quota.DefaultCachePolicy(),
	}
	f.envEnabled.Store(cfg.Enabled)
	f.polEnabled.Store(true)
	return f
}

// SetBroker wires an optional cross-process realtime.Broker for L1 cache coherence
// across sibling binaries (server, realtime-gateway, dokidoki-ops).
func (f *Factory) SetBroker(ctx context.Context, broker realtime.Broker) error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return nil
	}
	prevUnsub := f.brokerUnsub
	f.brokerUnsub = nil
	f.broker = broker
	f.mu.Unlock()

	if prevUnsub != nil {
		prevUnsub()
	}
	if broker == nil {
		return nil
	}
	subCtx := f.rootCtx
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	unsub, err := broker.Subscribe(subCtx, coherenceChannel, f.onCoherenceMessage)
	if err != nil {
		return err
	}
	if unsub != nil {
		f.mu.Lock()
		if f.closed || f.broker != broker {
			f.mu.Unlock()
			unsub()
		} else {
			f.brokerUnsub = unsub
			f.mu.Unlock()
		}
	}
	return nil
}

// WatchTopology subscribes to storage.Router updates and flushes all L1 namespaces
// whenever underlying datastore or cache bindings/endpoints swap epochs.
func (f *Factory) WatchTopology(router storage.Router) {
	if router == nil {
		return
	}
	initialSig := datastoreTopologySignature(router.Snapshot())

	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return
	}
	prevUnsub := f.topologyUnsub
	f.topologyUnsub = nil
	f.topologySig = initialSig
	f.mu.Unlock()

	if prevUnsub != nil {
		prevUnsub()
	}

	unsub := router.Subscribe(func(next storage.Topology) {
		nextSig := datastoreTopologySignature(next)
		f.mu.Lock()
		if f.closed {
			f.mu.Unlock()
			return
		}
		changed := nextSig != f.topologySig
		f.topologySig = nextSig
		f.mu.Unlock()
		if changed {
			f.FlushAll()
		}
	})
	if unsub != nil {
		f.mu.Lock()
		if f.closed {
			f.mu.Unlock()
			unsub()
		} else {
			f.topologyUnsub = unsub
			f.mu.Unlock()
		}
	}
}

// FlushAll purges every registered L1 namespace locally and broadcasts a cluster-wide
// invalidation across any attached realtime.Broker.
func (f *Factory) FlushAll() {
	f.flushAllLocal()
	f.publishCoherence(coherenceMessage{
		OriginNode: f.nodeID,
		Op:         "flush_all",
	})
}

func (f *Factory) flushAllLocal() {
	f.mu.Lock()
	list := append([]*namespace(nil), f.namespaces...)
	f.mu.Unlock()
	for _, ns := range list {
		ns.purgeLocal()
	}
}

func (f *Factory) publishCoherence(msg coherenceMessage) {
	f.mu.Lock()
	if f.closed || f.broker == nil {
		f.mu.Unlock()
		return
	}
	broker := f.broker
	f.mu.Unlock()

	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}
	pubCtx, cancel := context.WithTimeout(f.rootCtx, coherencePublishTimeout)
	defer cancel()
	if pubErr := broker.Publish(pubCtx, coherenceChannel, raw); pubErr != nil {
		return
	}
}

func (f *Factory) onCoherenceMessage(_ context.Context, payload []byte) {
	var msg coherenceMessage
	if err := json.Unmarshal(payload, &msg); err != nil {
		return
	}
	if msg.OriginNode == f.nodeID {
		return
	}
	switch msg.Op {
	case "flush_all":
		f.flushAllLocal()
	case "purge":
		if msg.Namespace == "" {
			return
		}
		f.mu.Lock()
		list := append([]*namespace(nil), f.namespaces...)
		f.mu.Unlock()
		for _, ns := range list {
			if ns.name == msg.Namespace {
				ns.purgeLocal()
			}
		}
	case "delete":
		if msg.Namespace == "" || msg.Key == "" {
			return
		}
		f.mu.Lock()
		list := append([]*namespace(nil), f.namespaces...)
		f.mu.Unlock()
		for _, ns := range list {
			if ns.name == msg.Namespace {
				ns.deleteLocal(msg.Key)
			}
		}
	}
}

func datastoreTopologySignature(top storage.Topology) string {
	var b strings.Builder
	b.WriteString(string(top.ClusterMode))
	b.WriteByte('|')
	for _, pair := range [][2]string{
		{"config", top.Bindings.Config},
		{"audit", top.Bindings.Audit},
		{"jobs", top.Bindings.Jobs},
		{"cache", top.Bindings.Cache},
		{"default", top.Bindings.Default},
	} {
		b.WriteString(pair[0])
		b.WriteByte('=')
		b.WriteString(pair[1])
		b.WriteByte(';')
	}
	for _, g := range slices.Sorted(maps.Keys(top.Bindings.Groups)) {
		b.WriteString("g.")
		b.WriteString(g)
		b.WriteByte('=')
		b.WriteString(top.Bindings.Groups[g])
		b.WriteByte(';')
	}
	for _, ext := range slices.Sorted(maps.Keys(top.Bindings.Extensions)) {
		b.WriteString("e.")
		b.WriteString(ext)
		b.WriteByte('=')
		b.WriteString(top.Bindings.Extensions[ext])
		b.WriteByte(';')
	}
	cordoned := slices.Clone(top.CordonedStores)
	slices.Sort(cordoned)
	b.WriteString("cordoned=")
	b.WriteString(strings.Join(cordoned, ","))
	b.WriteByte('|')
	for _, id := range slices.Sorted(maps.Keys(top.Stores)) {
		ep := top.Stores[id]
		if !storage.IsDataStoreKind(ep.Kind) && ep.Kind != storage.KindEphemeral {
			continue
		}
		b.WriteString(id)
		b.WriteByte(':')
		b.WriteString(ep.Driver)
		b.WriteByte(':')
		b.WriteString(string(ep.Kind))
		b.WriteByte(':')
		b.WriteString(ep.URI)
		b.WriteByte(':')
		b.WriteString(ep.Path)
		b.WriteByte(':')
		b.WriteString(ep.Database)
		b.WriteByte(';')
	}
	for _, pid := range slices.Sorted(maps.Keys(top.Pools)) {
		pool := top.Pools[pid]
		raw, err := json.Marshal(pool)
		if err == nil {
			b.WriteString("pool.")
			b.WriteString(pid)
			b.WriteByte('=')
			b.Write(raw)
			b.WriteByte(';')
		}
	}
	return b.String()
}

// ApplyPolicy dynamically updates global and per-namespace cache budgets from system.cache.policy.
func (f *Factory) ApplyPolicy(p quota.CachePolicy) {
	f.polEnabled.Store(p.Enabled)
	f.mu.Lock()
	f.policy = p
	list := append([]*namespace(nil), f.namespaces...)
	f.mu.Unlock()
	for _, ns := range list {
		ns.applyPolicy(p)
	}
}

func (f *Factory) isEnabled() bool {
	return f.envEnabled.Load() && f.polEnabled.Load()
}

type otterClock struct {
	now func() time.Time
}

func (c otterClock) NowNano() int64 {
	return c.now().UnixNano()
}

func (c otterClock) Tick(time.Duration) <-chan time.Time {
	return nil
}

type cachedItem struct {
	value any
	bytes int64
	ttl   time.Duration
}

type flightResult struct {
	val    any
	leader *byte
	hit    bool
}

type namespace struct {
	factory        *Factory
	name           string
	baseMaxEntries int
	baseMaxBytes   int64
	baseDefaultTTL time.Duration
	maxEntries     atomic.Int64
	nsEnabled      atomic.Bool
	weighted       bool
	maxEntryBytes  int64
	defaultTTLNano atomic.Int64
	loadTimeoutNs  atomic.Int64

	cache *otter.Cache[string, cachedItem]
	sf    singleflight.Group

	hitsCount      atomic.Int64
	missesCount    atomic.Int64
	loadsCount     atomic.Int64
	errorsCount    atomic.Int64
	evictionsCount atomic.Int64

	genMu    sync.Mutex
	purgeGen uint64
	inFlight map[string]int
	keyGen   map[string]uint64
}

func (n *namespace) applyPolicy(p quota.CachePolicy) {
	rule := p.ResolveNamespace(n.name, n.baseMaxEntries, n.baseMaxBytes, n.baseDefaultTTL)
	n.nsEnabled.Store(rule.Enabled)
	n.maxEntries.Store(int64(rule.MaxEntries))
	n.defaultTTLNano.Store(int64(rule.DefaultTTL))
	if rule.LoadTimeout > 0 {
		n.loadTimeoutNs.Store(int64(rule.LoadTimeout))
	}
	if !rule.Enabled {
		n.purgeLocal()
		return
	}
	n.trimToMaxEntries(context.Background())
}

func (n *namespace) activeEnabled() bool {
	return n.factory.isEnabled() && n.nsEnabled.Load()
}

func (n *namespace) activeDefaultTTL() time.Duration {
	return time.Duration(n.defaultTTLNano.Load())
}

func (n *namespace) activeLoadTimeout() time.Duration {
	d := time.Duration(n.loadTimeoutNs.Load())
	if d <= 0 {
		return 5 * time.Second
	}
	return d
}

func (f *Factory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	if !dependency.ValidName(spec.Name) || spec.MaxEntries <= 0 || spec.MaxBytes < 0 || spec.MaxEntryBytes < 0 {
		return nil, hotcache.ErrInvalidSpec
	}
	if f.registrar != nil {
		if err := f.registrar.RegisterReadCache(spec.Name); err != nil {
			return nil, fmt.Errorf("hotcache: register metric %q: %w", spec.Name, err)
		}
	}
	weighted := spec.MaxBytes > 0
	maxEntryBytes := spec.MaxEntryBytes
	if weighted && maxEntryBytes <= 0 {
		maxEntryBytes = spec.MaxBytes / 4
		if maxEntryBytes < 1 {
			maxEntryBytes = 1
		}
	}
	loadTimeout := spec.LoadTimeout
	if loadTimeout <= 0 {
		loadTimeout = 5 * time.Second
	}

	ns := &namespace{
		factory:        f,
		name:           spec.Name,
		baseMaxEntries: spec.MaxEntries,
		baseMaxBytes:   spec.MaxBytes,
		baseDefaultTTL: spec.DefaultTTL,
		weighted:       weighted,
		maxEntryBytes:  maxEntryBytes,
		inFlight:       make(map[string]int),
		keyGen:         make(map[string]uint64),
	}
	ns.nsEnabled.Store(true)
	ns.maxEntries.Store(int64(spec.MaxEntries))
	ns.defaultTTLNano.Store(int64(spec.DefaultTTL))
	ns.loadTimeoutNs.Store(int64(loadTimeout))

	opts := &otter.Options[string, cachedItem]{
		Clock: otterClock{now: f.now},
		ExpiryCalculator: otter.ExpiryWritingFunc(func(e otter.Entry[string, cachedItem]) time.Duration {
			if e.Value.ttl > 0 {
				return e.Value.ttl
			}
			if d := ns.activeDefaultTTL(); d > 0 {
				return d
			}
			return time.Nanosecond
		}),
		Executor: f.execute,
	}
	if weighted {
		opts.MaximumWeight = uint64(spec.MaxBytes)
		opts.Weigher = func(_ string, it cachedItem) uint32 {
			if it.bytes <= 1 {
				return 1
			}
			if it.bytes > math.MaxUint32 {
				return math.MaxUint32
			}
			return uint32(it.bytes)
		}
		opts.OnAtomicDeletion = func(e otter.DeletionEvent[string, cachedItem]) {
			if e.WasEvicted() {
				ns.recordEvicted(context.Background(), e.Value.bytes)
			}
		}
	} else {
		opts.MaximumSize = spec.MaxEntries
	}

	c, err := otter.New(opts)
	if err != nil {
		return nil, fmt.Errorf("hotcache: build cache %q: %w", spec.Name, err)
	}
	ns.cache = c

	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		c.StopAllGoroutines()
		return ns, nil
	}
	f.namespaces = append(f.namespaces, ns)
	f.mu.Unlock()
	return ns, nil
}

func (f *Factory) execute(fn func()) {
	if !f.tryAcquire() {
		return
	}
	defer f.wg.Done()
	fn()
}

func (f *Factory) tryAcquire() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return false
	}
	f.wg.Add(1)
	return true
}

// Close cancels in-flight detached singleflight loads, waits for all tracked
// loaders and maintenance tasks to reach quiescence, and clears all namespaces.
func (f *Factory) Close(ctx context.Context) error {
	f.mu.Lock()
	f.closed = true
	cancel := f.rootCancel
	bUnsub := f.brokerUnsub
	f.brokerUnsub = nil
	tUnsub := f.topologyUnsub
	f.topologyUnsub = nil
	namespaces := append([]*namespace(nil), f.namespaces...)
	f.mu.Unlock()

	if bUnsub != nil {
		bUnsub()
	}
	if tUnsub != nil {
		tUnsub()
	}
	cancel()
	for _, ns := range namespaces {
		ns.cache.StopAllGoroutines()
	}

	done := make(chan struct{})
	go func() {
		f.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	for _, ns := range namespaces {
		ns.purgeLocal()
	}
	return nil
}

func (n *namespace) record(ctx context.Context, outcome string, d time.Duration) {
	switch outcome {
	case "hit":
		n.hitsCount.Add(1)
	case "load":
		n.missesCount.Add(1)
		n.loadsCount.Add(1)
	case "bypass", "join", "superseded", "oversize":
		n.missesCount.Add(1)
	case "error":
		n.errorsCount.Add(1)
	}
	if n.factory.observer != nil {
		n.factory.observer.Record(ctx, telemetry.Sample{
			Signal:    "read.cache",
			Operation: n.name,
			Outcome:   outcome,
			Duration:  d,
		})
	}
}

func (n *namespace) recordEvicted(ctx context.Context, bytes int64) {
	n.evictionsCount.Add(1)
	if n.weighted && bytes > 0 && n.factory.counter != nil {
		n.factory.counter.Add(ctx, bytes, telemetry.Attr{Name: "read_cache_evicted_bytes", Value: n.name})
	}
}

func (n *namespace) normalizeWeight(raw int64) (int64, bool) {
	if n.maxEntryBytes > 0 {
		size := raw
		if size < 1 {
			size = 1
		}
		if size > n.maxEntryBytes {
			return 0, false
		}
		if n.weighted {
			return size, true
		}
		return 0, true
	}
	if !n.weighted {
		return 0, true
	}
	if raw < 1 {
		return 1, true
	}
	return raw, true
}

// trimToMaxEntries trims coldest entries when a namespace exceeds its active entry cap.
func (n *namespace) trimToMaxEntries(ctx context.Context) {
	capEntries := int(n.maxEntries.Load())
	if capEntries <= 0 {
		return
	}
	excess := n.cache.EstimatedSize() - capEntries
	if excess <= 0 {
		return
	}
	type victim struct {
		key   string
		bytes int64
	}
	victims := make([]victim, 0, excess)
	for e := range n.cache.Coldest() {
		victims = append(victims, victim{key: e.Key, bytes: e.Value.bytes})
		if len(victims) >= excess {
			break
		}
	}
	for _, v := range victims {
		if _, removed := n.cache.Invalidate(v.key); removed {
			n.recordEvicted(ctx, v.bytes)
		}
	}
}

func (n *namespace) enforceEntryCapWhenWeighted(ctx context.Context) {
	if !n.weighted {
		return
	}
	n.trimToMaxEntries(ctx)
}

func (n *namespace) Get(ctx context.Context, key string) (any, bool) {
	if !n.activeEnabled() {
		return nil, false
	}
	it, ok := n.cache.GetIfPresent(key)
	if !ok {
		n.missesCount.Add(1)
		return nil, false
	}
	n.record(ctx, "hit", 0)
	return it.value, true
}

func (n *namespace) Set(ctx context.Context, key string, entry hotcache.Entry) {
	if !n.activeEnabled() {
		return
	}
	ttl := entry.TTL
	if ttl == 0 {
		ttl = n.activeDefaultTTL()
	}
	if ttl <= 0 {
		return
	}
	size, fits := n.normalizeWeight(entry.Bytes)
	if !fits {
		n.record(ctx, "oversize", 0)
		return
	}
	n.genMu.Lock()
	if n.inFlight[key] > 0 {
		n.keyGen[key]++
	}
	n.cache.Set(key, cachedItem{value: entry.Value, bytes: size, ttl: ttl})
	n.genMu.Unlock()
	n.enforceEntryCapWhenWeighted(ctx)
}

func (n *namespace) deleteLocal(key string) {
	n.genMu.Lock()
	if n.inFlight[key] > 0 {
		n.keyGen[key]++
	}
	n.cache.Invalidate(key)
	n.genMu.Unlock()
	n.sf.Forget(key)
}

func (n *namespace) Delete(key string) {
	n.deleteLocal(key)
	n.factory.publishCoherence(coherenceMessage{
		OriginNode: n.factory.nodeID,
		Op:         "delete",
		Namespace:  n.name,
		Key:        key,
	})
}

func (n *namespace) purgeLocal() {
	n.genMu.Lock()
	n.purgeGen++
	clear(n.keyGen)
	n.cache.InvalidateAll()
	n.genMu.Unlock()
}

func (n *namespace) Purge() {
	n.purgeLocal()
	n.factory.publishCoherence(coherenceMessage{
		OriginNode: n.factory.nodeID,
		Op:         "purge",
		Namespace:  n.name,
	})
}

func (n *namespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	start := n.factory.now()
	if !n.activeEnabled() {
		entry, err := load(ctx)
		if err != nil {
			n.record(ctx, "error", n.factory.now().Sub(start))
			return nil, err
		}
		n.record(ctx, "bypass", n.factory.now().Sub(start))
		return entry.Value, nil
	}

	if it, ok := n.cache.GetIfPresent(key); ok {
		n.record(ctx, "hit", n.factory.now().Sub(start))
		return it.value, nil
	}
	if err := ctx.Err(); err != nil {
		n.record(ctx, "wait_canceled", n.factory.now().Sub(start))
		return nil, err
	}

	// If the factory is already closing, run directly against caller ctx without spawning.
	if !n.factory.tryAcquire() {
		entry, err := load(ctx)
		if err != nil {
			n.record(ctx, "error", n.factory.now().Sub(start))
			return nil, err
		}
		n.record(ctx, "bypass", n.factory.now().Sub(start))
		return entry.Value, nil
	}
	defer n.factory.wg.Done()

	loadBase := n.factory.rootCtx
	if info, ok := operation.From(ctx); ok {
		loadBase = operation.With(loadBase, info)
	}
	leaderToken := new(byte)

	ch := n.sf.DoChan(key, func() (res any, err error) {
		if !n.factory.tryAcquire() {
			return flightResult{leader: leaderToken}, context.Canceled
		}
		defer n.factory.wg.Done()

		if it, ok := n.cache.GetIfPresent(key); ok {
			return flightResult{val: it.value, leader: leaderToken, hit: true}, nil
		}

		n.genMu.Lock()
		n.inFlight[key]++
		startPurge := n.purgeGen
		startKeyGen := n.keyGen[key]
		n.genMu.Unlock()

		loadCtx, cancel := context.WithTimeout(loadBase, n.activeLoadTimeout())
		defer cancel()

		var entry hotcache.Entry
		defer func() {
			if r := recover(); r != nil {
				err = errors.New("hotcache: loader panic")
			}
			doneAt := n.factory.now()
			var outcome string
			var trimWeighted bool

			n.genMu.Lock()
			superseded := n.purgeGen != startPurge || n.keyGen[key] != startKeyGen
			n.inFlight[key]--
			if n.inFlight[key] == 0 {
				delete(n.keyGen, key)
			}
			switch {
			case err != nil:
				outcome = "error"
			case superseded:
				outcome = "superseded"
			default:
				ttl := entry.TTL
				if ttl == 0 {
					ttl = n.activeDefaultTTL()
				}
				if ttl <= 0 {
					outcome = "bypass"
				} else if size, fits := n.normalizeWeight(entry.Bytes); !fits {
					outcome = "oversize"
				} else {
					n.cache.Set(key, cachedItem{value: entry.Value, bytes: size, ttl: ttl})
					trimWeighted = true
					outcome = "load"
				}
			}
			n.genMu.Unlock()

			if trimWeighted {
				n.enforceEntryCapWhenWeighted(loadCtx)
			}
			n.record(loadCtx, outcome, doneAt.Sub(start))
			res = flightResult{val: entry.Value, leader: leaderToken}
		}()

		entry, err = load(loadCtx)
		return flightResult{val: entry.Value, leader: leaderToken}, err
	})

	select {
	case out := <-ch:
		fr, _ := out.Val.(flightResult)
		isLeader := fr.leader == leaderToken
		if out.Err != nil {
			if !isLeader {
				n.record(ctx, "error", n.factory.now().Sub(start))
			}
			return nil, out.Err
		}
		if fr.hit {
			n.record(ctx, "hit", n.factory.now().Sub(start))
		} else if !isLeader {
			n.record(ctx, "join", n.factory.now().Sub(start))
		}
		return fr.val, nil
	case <-ctx.Done():
		n.record(ctx, "wait_canceled", n.factory.now().Sub(start))
		return nil, ctx.Err()
	}
}
