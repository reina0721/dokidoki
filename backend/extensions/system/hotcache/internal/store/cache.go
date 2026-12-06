package store

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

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
	enabled    bool
	now        func() time.Time
	observer   telemetry.Observer
	counter    telemetry.Counter
	registrar  telemetry.ReadCacheRegistrar
	rootCtx    context.Context
	rootCancel context.CancelFunc

	mu         sync.Mutex
	closed     bool
	namespaces []*namespace
	wg         sync.WaitGroup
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
	return &Factory{
		enabled:    cfg.Enabled,
		now:        now,
		observer:   obs,
		counter:    counter,
		registrar:  registrar,
		rootCtx:    rootCtx,
		rootCancel: rootCancel,
	}
}

func (f *Factory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	if !dependency.ValidName(spec.Name) || spec.MaxEntries <= 0 || spec.MaxBytes <= 0 {
		return nil, hotcache.ErrInvalidSpec
	}
	if f.registrar != nil {
		if err := f.registrar.RegisterReadCache(spec.Name); err != nil {
			return nil, fmt.Errorf("hotcache: register metric %q: %w", spec.Name, err)
		}
	}
	shards := normalizeShards(spec.Shards)
	maxEntryBytes := spec.MaxEntryBytes
	if maxEntryBytes <= 0 {
		maxEntryBytes = spec.MaxBytes / 4
		if maxEntryBytes < 1 {
			maxEntryBytes = 1
		}
	}
	loadTimeout := spec.LoadTimeout
	if loadTimeout <= 0 {
		loadTimeout = 5 * time.Second
	}
	perEntries := (spec.MaxEntries + shards - 1) / shards
	if perEntries < 1 {
		perEntries = 1
	}
	perBytes := (spec.MaxBytes + int64(shards) - 1) / int64(shards)
	if perBytes < 1 {
		perBytes = 1
	}
	ns := &namespace{
		factory:       f,
		name:          spec.Name,
		defaultTTL:    spec.DefaultTTL,
		maxEntryBytes: maxEntryBytes,
		loadTimeout:   loadTimeout,
		mask:          uint64(shards - 1),
		shards:        make([]*shard, shards),
	}
	for i := 0; i < shards; i++ {
		ns.shards[i] = &shard{
			maxEntries: perEntries,
			maxBytes:   perBytes,
			entries:    make(map[string]*list.Element),
			lru:        list.New(),
			flights:    make(map[string]*flight),
		}
	}
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return ns, nil
	}
	f.namespaces = append(f.namespaces, ns)
	f.mu.Unlock()
	return ns, nil
}

// Close cancels in-flight detached singleflight loads, waits for them to exit,
// and releases all cached entries across namespaces. Idempotent.
func (f *Factory) Close(ctx context.Context) error {
	f.mu.Lock()
	f.closed = true
	cancel := f.rootCancel
	namespaces := append([]*namespace(nil), f.namespaces...)
	f.mu.Unlock()

	cancel()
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
		ns.Purge()
	}
	return nil
}

func (f *Factory) acquireLeader() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return false
	}
	f.wg.Add(1)
	return true
}

func normalizeShards(n int) int {
	if n <= 0 {
		return 32
	}
	if n > 256 {
		return 256
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

type item struct {
	key       string
	value     any
	bytes     int64
	expiresAt time.Time
}

type flight struct {
	done       chan struct{}
	val        any
	err        error
	superseded bool
}

type shard struct {
	mu         sync.Mutex
	maxEntries int
	maxBytes   int64
	usedBytes  int64
	entries    map[string]*list.Element
	lru        *list.List
	flights    map[string]*flight
}

type namespace struct {
	factory       *Factory
	name          string
	defaultTTL    time.Duration
	maxEntryBytes int64
	loadTimeout   time.Duration
	mask          uint64
	shards        []*shard
}

func (n *namespace) shardFor(key string) *shard {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key)) // fnv64a.Write never returns an error
	return n.shards[h.Sum64()&n.mask]
}

func (n *namespace) record(ctx context.Context, outcome string, d time.Duration) {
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
	if bytes > 0 && n.factory.counter != nil {
		n.factory.counter.Add(ctx, bytes, telemetry.Attr{Name: "read_cache_evicted_bytes", Value: n.name})
	}
}

func (n *namespace) Get(ctx context.Context, key string) (any, bool) {
	if !n.factory.enabled || n.defaultTTL <= 0 {
		return nil, false
	}
	now := n.factory.now()
	sh := n.shardFor(key)
	sh.mu.Lock()
	el, ok := sh.entries[key]
	if !ok {
		sh.mu.Unlock()
		return nil, false
	}
	it := el.Value.(*item)
	if !now.Before(it.expiresAt) {
		evicted := sh.removeLocked(el)
		sh.mu.Unlock()
		n.recordEvicted(ctx, evicted)
		return nil, false
	}
	sh.lru.MoveToBack(el)
	val := it.value
	sh.mu.Unlock()
	n.record(ctx, "hit", 0)
	return val, true
}

func (n *namespace) Set(ctx context.Context, key string, entry hotcache.Entry) {
	if !n.factory.enabled {
		return
	}
	ttl := entry.TTL
	if ttl == 0 {
		ttl = n.defaultTTL
	}
	if ttl <= 0 {
		return
	}
	size := entry.Bytes
	if size < 1 {
		size = 1
	}
	if size > n.maxEntryBytes {
		n.record(ctx, "oversize", 0)
		return
	}
	now := n.factory.now()
	sh := n.shardFor(key)
	sh.mu.Lock()
	evicted := sh.putLocked(key, entry.Value, size, now.Add(ttl))
	sh.mu.Unlock()
	n.recordEvicted(ctx, evicted)
}

func (n *namespace) Delete(key string) {
	sh := n.shardFor(key)
	sh.mu.Lock()
	if el, ok := sh.entries[key]; ok {
		sh.removeLocked(el)
	}
	if fl := sh.flights[key]; fl != nil {
		fl.superseded = true
	}
	sh.mu.Unlock()
}

func (n *namespace) Purge() {
	for _, sh := range n.shards {
		sh.mu.Lock()
		sh.entries = make(map[string]*list.Element)
		sh.lru.Init()
		sh.usedBytes = 0
		for _, fl := range sh.flights {
			fl.superseded = true
		}
		sh.mu.Unlock()
	}
}

func (n *namespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	start := n.factory.now()
	if !n.factory.enabled {
		entry, err := load(ctx)
		if err != nil {
			n.record(ctx, "error", n.factory.now().Sub(start))
			return nil, err
		}
		n.record(ctx, "bypass", n.factory.now().Sub(start))
		return entry.Value, nil
	}

	sh := n.shardFor(key)
	sh.mu.Lock()
	var expiredBytes int64
	if el, ok := sh.entries[key]; ok {
		it := el.Value.(*item)
		if start.Before(it.expiresAt) {
			sh.lru.MoveToBack(el)
			val := it.value
			sh.mu.Unlock()
			n.record(ctx, "hit", n.factory.now().Sub(start))
			return val, nil
		}
		expiredBytes = sh.removeLocked(el)
	}
	if existing := sh.flights[key]; existing != nil {
		sh.mu.Unlock()
		n.recordEvicted(ctx, expiredBytes)
		select {
		case <-existing.done:
			if existing.err != nil {
				n.record(ctx, "error", n.factory.now().Sub(start))
			} else {
				n.record(ctx, "join", n.factory.now().Sub(start))
			}
			return existing.val, existing.err
		case <-ctx.Done():
			n.record(ctx, "wait_canceled", n.factory.now().Sub(start))
			return nil, ctx.Err()
		}
	}

	// If the factory is already closing, run directly against caller ctx without spawning.
	if !n.factory.acquireLeader() {
		sh.mu.Unlock()
		n.recordEvicted(ctx, expiredBytes)
		entry, err := load(ctx)
		if err != nil {
			n.record(ctx, "error", n.factory.now().Sub(start))
			return nil, err
		}
		n.record(ctx, "bypass", n.factory.now().Sub(start))
		return entry.Value, nil
	}

	fl := &flight{done: make(chan struct{})}
	sh.flights[key] = fl
	sh.mu.Unlock()
	n.recordEvicted(ctx, expiredBytes)

	loadBase := n.factory.rootCtx
	if info, ok := operation.From(ctx); ok {
		loadBase = operation.With(loadBase, info)
	}
	go func() {
		defer n.factory.wg.Done()
		loadCtx, cancel := context.WithTimeout(loadBase, n.loadTimeout)
		defer cancel()

		var (
			entry hotcache.Entry
			err   error
		)
		defer func() {
			if r := recover(); r != nil {
				err = errors.New("hotcache: loader panic")
			}
			doneAt := n.factory.now()
			var evicted int64
			var outcome string

			sh.mu.Lock()
			if sh.flights[key] == fl {
				delete(sh.flights, key)
			}
			fl.val = entry.Value
			fl.err = err
			switch {
			case err != nil:
				outcome = "error"
			case fl.superseded:
				outcome = "superseded"
			default:
				ttl := entry.TTL
				if ttl == 0 {
					ttl = n.defaultTTL
				}
				if ttl <= 0 {
					outcome = "bypass"
				} else {
					size := entry.Bytes
					if size < 1 {
						size = 1
					}
					if size > n.maxEntryBytes {
						outcome = "oversize"
					} else {
						evicted = sh.putLocked(key, entry.Value, size, doneAt.Add(ttl))
						outcome = "load"
					}
				}
			}
			close(fl.done)
			sh.mu.Unlock()

			n.recordEvicted(loadCtx, evicted)
			n.record(loadCtx, outcome, doneAt.Sub(start))
		}()

		entry, err = load(loadCtx)
	}()

	select {
	case <-fl.done:
		return fl.val, fl.err
	case <-ctx.Done():
		n.record(ctx, "wait_canceled", n.factory.now().Sub(start))
		return nil, ctx.Err()
	}
}

func (s *shard) removeLocked(el *list.Element) int64 {
	it := el.Value.(*item)
	delete(s.entries, it.key)
	s.lru.Remove(el)
	s.usedBytes -= it.bytes
	if s.usedBytes < 0 {
		s.usedBytes = 0
	}
	return it.bytes
}

func (s *shard) putLocked(key string, val any, size int64, expiresAt time.Time) int64 {
	var evicted int64
	if el, ok := s.entries[key]; ok {
		it := el.Value.(*item)
		s.usedBytes -= it.bytes
		it.value = val
		it.bytes = size
		it.expiresAt = expiresAt
		s.usedBytes += size
		s.lru.MoveToBack(el)
	} else {
		it := &item{key: key, value: val, bytes: size, expiresAt: expiresAt}
		s.entries[key] = s.lru.PushBack(it)
		s.usedBytes += size
	}
	for (len(s.entries) > s.maxEntries || s.usedBytes > s.maxBytes) && s.lru.Len() > 0 {
		front := s.lru.Front()
		evicted += s.removeLocked(front)
	}
	return evicted
}
