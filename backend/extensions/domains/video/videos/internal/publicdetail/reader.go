package publicdetail

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

const (
	loaders       = 16
	perKeyWaiters = 64
	totalWaiters  = 256
	loadTimeout   = 3 * time.Second
)

var changed = errors.New("public video detail revision changed")
var oversized = errors.New("public video detail exceeds the per-item budget")

type Source interface {
	PrivateView(context.Context) (bool, error)
	Revision(context.Context, int64) (Version, bool, error)
	Public(context.Context, int64, Version) ([]byte, bool, error)
	Current(context.Context, int64) (map[string]any, bool, error)
	Materialize([]byte) (map[string]any, error)
}
type flight struct {
	key       key
	done      chan struct{}
	abandoned chan struct{}
	cancel    context.CancelFunc
	operation operation.Info
	waiters   int
	raw       []byte
	err       error
}
type limit struct{ slots, admitted chan struct{} }

func newLimit(slots int) limit {
	return limit{make(chan struct{}, slots), make(chan struct{}, totalWaiters)}
}
func (l limit) acquire(ctx context.Context, stop <-chan struct{}) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-stop:
		return nil, context.Canceled
	default:
	}
	select {
	case l.admitted <- struct{}{}:
	default:
		return nil, context.DeadlineExceeded
	}
	select {
	case l.slots <- struct{}{}:
		release := func() { <-l.slots; <-l.admitted }
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}
		select {
		case <-stop:
			release()
			return nil, context.Canceled
		default:
			return release, nil
		}
	case <-ctx.Done():
		<-l.admitted
		return nil, ctx.Err()
	case <-stop:
		<-l.admitted
		return nil, context.Canceled
	}
}

type Reader struct {
	api.Views
	source          Source
	cfg             Settings
	observer        telemetry.Observer
	shards          [shardCount]shard
	check, direct   limit
	jobs            chan *flight
	shadows         chan shadowCheck
	shadowSlots     chan struct{}
	stop            chan struct{}
	mu              sync.Mutex
	stopped         bool
	flights         map[key]*flight
	active, waiters int
}

func New(strict api.Views, src Source, cfg Settings, observer telemetry.Observer) *Reader {
	return &Reader{Views: strict, source: src, cfg: cfg, observer: observer, check: newLimit(32), direct: newLimit(16), jobs: make(chan *flight, loaders), shadows: make(chan shadowCheck, loaders), shadowSlots: make(chan struct{}, loaders), stop: make(chan struct{}), flights: make(map[key]*flight)}
}
func (r *Reader) Unit() host.Unit {
	return host.Unit{ID: "domains.videos.read", Start: func(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
		for i := range loaders {
			if err := tasks.Go("public-detail-"+strconv.Itoa(i), true, r.worker); err != nil {
				return err
			}
		}
		if r.cfg.Mode == "shadow" {
			return tasks.Go("public-detail-shadow", true, r.shadowWorker)
		}
		return nil
	}, Quiesce: func(context.Context) error { r.Close(); return nil }}
}
func (r *Reader) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return
	}
	r.stopped = true
	close(r.stop)
	for _, f := range r.flights {
		r.abandon(f)
	}
	for len(r.jobs) > 0 {
		select {
		case <-r.jobs:
			r.active--
		default:
		}
	}
	for i := range r.shards {
		s := &r.shards[i]
		s.Lock()
		clear(s.table)
		s.recent.Init()
		s.bytes = 0
		s.Unlock()
	}
}
func (r *Reader) observe(ctx context.Context, outcome string, since time.Time) {
	if r.observer != nil {
		defer func() { _ = recover() }()
		r.observer.Record(ctx, telemetry.Sample{Signal: "video.detail", Operation: "public_base", Outcome: outcome, Duration: time.Since(since)})
	}
}

// Sum evictions outside both cache locks. A concurrent request can drain the
// same shard first; the instance-level byte counter receives each byte once.
func (r *Reader) recordEvictions(ctx context.Context, sh *shard) {
	n := sh.retired.Swap(0)
	if n <= 0 {
		return
	}
	if counter, ok := r.observer.(telemetry.Counter); ok {
		defer func() { _ = recover() }()
		counter.Add(ctx, n, telemetry.Attr{Name: "counter", Value: "video.detail.evicted_bytes"})
	}
}

func (r *Reader) fallback(ctx context.Context, id int64, primary bool) (map[string]any, bool, error) {
	release, err := r.direct.acquire(ctx, r.stop)
	if err != nil {
		return nil, false, err
	}
	defer release()
	if primary {
		return r.source.Current(ctx, id)
	}
	return r.Views.FindDetail(ctx, id)
}
func (r *Reader) FindDetail(ctx context.Context, id int64) (map[string]any, bool, error) {
	private, err := r.source.PrivateView(ctx)
	if err != nil {
		return nil, false, err
	}
	if private || !r.cfg.Selected(id) {
		return r.fallback(ctx, id, false)
	}
	if r.cfg.Mode == "shadow" {
		row, found, err := r.fallback(ctx, id, false)
		if err == nil && ctx.Err() == nil {
			r.enqueueShadow(ctx, id, row, found)
		}
		return row, found, err
	}
	return r.versioned(ctx, id)
}

func (r *Reader) versioned(ctx context.Context, id int64) (map[string]any, bool, error) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	release, err := r.check.acquire(ctx, r.stop)
	if err != nil {
		return nil, false, err
	}
	revision, usable, err := r.source.Revision(ctx, id)
	release()
	if err != nil {
		return nil, false, err
	}
	k := key{namespace: "videos/public-detail-v1/" + r.cfg.Namespace, id: id, version: revision}
	sh := &r.shards[uint64(id)%shardCount]
	defer r.recordEvictions(ctx, sh)
	// A concurrent read observed a different generation. Discard its late work.
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return nil, false, context.Canceled
	}
	displaced := 0
	for other, f := range r.flights {
		if other.id == id && (!usable || other != k) {
			r.abandon(f)
			displaced++
		}
	}
	r.mu.Unlock()
	for range displaced {
		r.observe(ctx, "superseded", started)
	}
	var raw []byte
	if r.cfg.Mode != "flight" {
		raw = sh.get(k, time.Now())
	}
	if !usable {
		r.observe(ctx, "unversioned", started)
		return r.fallback(ctx, id, true)
	}
	if raw != nil {
		r.observe(ctx, "hit", started)
	} else {
		var fallback bool
		raw, fallback, err = r.wait(ctx, k)
		if err != nil {
			return nil, false, err
		}
		if fallback {
			r.observe(ctx, "bypass", started)
			return r.fallback(ctx, id, true)
		}
	}
	row, err := r.source.Materialize(raw)
	if err != nil {
		return nil, false, err
	}
	return row, true, nil
}
func (r *Reader) abandon(f *flight) {
	if r.flights[f.key] != f {
		return
	}
	delete(r.flights, f.key)
	close(f.abandoned)
	if f.cancel != nil {
		f.cancel()
	}
}
func (r *Reader) wait(ctx context.Context, k key) ([]byte, bool, error) {
	started := time.Now()
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return nil, false, context.Canceled
	}
	if r.cfg.Mode != "flight" {
		if raw := r.shards[uint64(k.id)%shardCount].get(k, time.Now()); raw != nil {
			r.mu.Unlock()
			r.observe(ctx, "hit", started)
			return raw, false, nil
		}
	}
	f := r.flights[k]
	if r.waiters >= totalWaiters || f != nil && f.waiters >= perKeyWaiters || f == nil && r.active >= loaders {
		r.mu.Unlock()
		return nil, true, nil
	}
	outcome := "join"
	if f == nil {
		info, _ := operation.From(ctx)
		f = &flight{key: k, done: make(chan struct{}), abandoned: make(chan struct{}), operation: operation.Info{CorrelationID: info.CorrelationID, TraceLink: info.TraceLink}}
		r.flights[k] = f
		r.active++
		r.jobs <- f
		outcome = "load"
	}
	f.waiters++
	r.waiters++
	r.mu.Unlock()
	defer r.observe(ctx, outcome, started)
	defer func() {
		r.mu.Lock()
		f.waiters--
		r.waiters--
		if f.waiters == 0 {
			r.abandon(f)
		}
		r.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		r.observe(ctx, "wait_canceled", started)
		return nil, false, ctx.Err()
	case <-r.stop:
		return nil, false, context.Canceled
	case <-f.abandoned:
		return nil, true, nil
	case <-f.done:
		if err := ctx.Err(); err != nil {
			r.observe(ctx, "wait_canceled", started)
			return nil, false, err
		}
		if errors.Is(f.err, changed) || errors.Is(f.err, oversized) {
			return nil, true, nil
		}
		return f.raw, false, f.err
	}
}
func (r *Reader) worker(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.stop:
			return nil
		case f := <-r.jobs:
			r.run(ctx, f)
		}
	}
}
func (r *Reader) run(runtime context.Context, f *flight) {
	r.mu.Lock()
	if r.flights[f.key] != f {
		r.active--
		r.mu.Unlock()
		return
	}
	info, _ := operation.From(runtime)
	if f.operation.CorrelationID != "" {
		info.CorrelationID = f.operation.CorrelationID
	}
	info.TraceLink = f.operation.TraceLink
	ctx, cancel := context.WithTimeout(operation.With(runtime, info), loadTimeout)
	f.cancel = cancel
	r.mu.Unlock()
	defer cancel()
	begin := time.Now()
	raw, found, err := r.source.Public(ctx, f.key.id, f.key.version)
	if err == nil {
		if !found {
			err = changed
		} else if cap(raw) > maxItem {
			err = oversized
		} else {
			version, current, checkErr := r.source.Revision(ctx, f.key.id)
			err = checkErr
			if err == nil && (!current || version != f.key.version) {
				err = changed
			}
		}
	}
	sh := &r.shards[uint64(f.key.id)%shardCount]
	defer r.recordEvictions(ctx, sh)
	var declined string
	defer func() {
		if declined != "" {
			r.observe(ctx, declined, begin)
		}
	}()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.active--
	if r.flights[f.key] != f {
		return
	}
	delete(r.flights, f.key)
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	if errors.Is(err, changed) {
		declined = "superseded"
	}
	if errors.Is(err, oversized) {
		declined = "oversize"
	}
	if err == nil && r.cfg.Mode != "flight" {
		sh.put(f.key, raw, time.Now())
	}
	f.raw, f.err = raw, err
	close(f.done)
}
