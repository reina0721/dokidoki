package publicdetail

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type privateKey struct{}
type call struct {
	ctx     context.Context
	v       Version
	release chan struct{}
}
type source struct {
	api.Views
	revision               atomic.Int64
	strict, primary, loads atomic.Int64
	started                chan call
}

func (s *source) PrivateView(ctx context.Context) (bool, error) { return false, nil }

func (s *source) Revision(context.Context, int64) (Version, bool, error) {
	n := s.revision.Load()
	return Version{VideoRevision: n}, n > 0, nil
}
func (s *source) Public(ctx context.Context, id int64, v Version) ([]byte, bool, error) {
	s.loads.Add(1)
	c := call{ctx, v, make(chan struct{})}
	select {
	case s.started <- c:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	select {
	case <-c.release:
		return []byte(strconv.FormatInt(v.VideoRevision, 10)), true, nil
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
}
func (s *source) Materialize(b []byte) (map[string]any, error) {
	return map[string]any{"public": string(b), "uploaderInfo": map[string]any{}}, nil
}
func (s *source) Current(context.Context, int64) (map[string]any, bool, error) {
	s.primary.Add(1)
	n := s.revision.Load()
	if n == 0 {
		return nil, false, nil
	}
	row, _ := s.Materialize([]byte(strconv.FormatInt(n, 10)))
	return row, true, nil
}
func (s *source) FindDetail(ctx context.Context, id int64) (map[string]any, bool, error) {
	s.strict.Add(1)
	return s.Current(ctx, id)
}
func startReader(t *testing.T) (*source, *Reader) { return observedReader(t, nil) }
func observedReader(t *testing.T, obs telemetry.Observer) (*source, *Reader) {
	t.Helper()
	s := &source{started: make(chan call, 32)}
	s.revision.Store(1)
	r := New(s, s, Settings{Mode: "l1", Namespace: "test-source", Percent: 100}, obs)
	app, err := host.New(host.Plan{Units: []host.Unit{r.Unit()}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return s, r
}

type outcome struct {
	row   map[string]any
	found bool
	err   error
}

func readAsync(ctx context.Context, r *Reader, id int64) <-chan outcome {
	ch := make(chan outcome, 1)
	go func() { row, found, err := r.FindDetail(ctx, id); ch <- outcome{row, found, err} }()
	return ch
}
func await[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(4 * time.Second):
		t.Fatal("reader did not settle")
		var zero T
		return zero
	}
}
func awaitWaiters(t *testing.T, r *Reader, n int) {
	t.Helper()
	end := time.Now().Add(2 * time.Second)
	for {
		r.mu.Lock()
		got := r.waiters
		r.mu.Unlock()
		if got == n {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("waiters %d, want %d", got, n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestHotReadersHaveIndependentCancellationPrivateViewsAndHostCorrelation(t *testing.T) {
	o := new(evictionObserver)
	s, r := observedReader(t, o)
	ctx, cancel := context.WithCancel(operation.With(context.WithValue(t.Context(), privateKey{}, "cookie"), operation.Info{Owner: "request", Name: "private", CorrelationID: "server-trace"}))
	a := readAsync(ctx, r, 41)
	load := await(t, s.started)
	if info, ok := operation.From(load.ctx); !ok || info.CorrelationID != "server-trace" || info.Owner == "request" || load.ctx.Value(privateKey{}) != nil {
		t.Fatal("loader inherited a request context or lost correlation", info)
	}
	b := readAsync(t.Context(), r, 41)
	awaitWaiters(t, r, 2)
	cancel()
	if !errors.Is(await(t, a).err, context.Canceled) || load.ctx.Err() != nil {
		t.Fatal("one departing waiter canceled the shared task")
	}
	close(load.release)
	second := await(t, b)
	if second.err != nil || !second.found {
		t.Fatal(second)
	}
	second.row["uploaderInfo"].(map[string]any)["isSelf"] = true
	hit, found, err := r.FindDetail(t.Context(), 41)
	if !found || err != nil || hit["uploaderInfo"].(map[string]any)["isSelf"] != nil || s.loads.Load() != 1 {
		t.Fatal(hit, found, err, s.loads.Load())
	}
	ctx2, cancel2 := context.WithCancel(t.Context())
	lost := readAsync(ctx2, r, 42)
	alone := await(t, s.started)
	cancel2()
	if !errors.Is(await(t, lost).err, context.Canceled) {
		t.Fatal("caller cancellation lost")
	}
	await(t, alone.ctx.Done())
	later := readAsync(t.Context(), r, 42)
	reload := await(t, s.started)
	close(reload.release)
	if await(t, later).err != nil || s.loads.Load() != 3 {
		t.Fatal("abandoned load resurfaced")
	}
	if o.canceled.Load() != 2 {
		t.Fatal("canceled waiter count", o.canceled.Load())
	}
}

func TestWithdrawalAndOutOfOrderLoaderCannotPublishPriorGeneration(t *testing.T) {
	o := new(evictionObserver)
	s, r := observedReader(t, o)
	one := readAsync(t.Context(), r, 41)
	old := await(t, s.started)
	s.revision.Store(2)
	two := readAsync(t.Context(), r, 41)
	fresh := await(t, s.started)
	if o.superseded.Load() != 1 {
		t.Fatal("discarded loader count", o.superseded.Load())
	}
	if fresh.v.VideoRevision != 2 {
		t.Fatal(fresh.v)
	}
	close(fresh.release)
	for _, out := range []outcome{await(t, one), await(t, two)} {
		if out.err != nil || out.row["public"] != "2" {
			t.Fatal("old public generation escaped", out)
		}
	}
	await(t, old.ctx.Done())
	// Withdrawal while a full read has already captured the old positive.
	s.revision.Store(3)
	three := readAsync(t.Context(), r, 41)
	prior := await(t, s.started)
	s.revision.Store(0)
	close(prior.release)
	if res := await(t, three); res.err != nil || res.found {
		t.Fatal("withdrawn row escaped", res)
	}
	if _, found, err := r.FindDetail(t.Context(), 41); found || err != nil {
		t.Fatal("negative was not authoritative", found, err)
	}
	s.revision.Store(4)
	next := readAsync(t.Context(), r, 41)
	c := await(t, s.started)
	close(c.release)
	if res := await(t, next); res.row["public"] != "4" {
		t.Fatal(res)
	}
}

func TestFanoutDistinctKeysAndFallbackBudgets(t *testing.T) {
	s, r := startReader(t)
	pending := make([]<-chan outcome, 0, perKeyWaiters)
	for range perKeyWaiters {
		pending = append(pending, readAsync(t.Context(), r, 41))
	}
	call := await(t, s.started)
	awaitWaiters(t, r, perKeyWaiters)
	if _, _, err := r.FindDetail(t.Context(), 41); err != nil || s.primary.Load() != 1 {
		t.Fatal("per-key overflow", s.primary.Load(), err)
	}
	var others []<-chan outcome
	for i := range loaders - 1 {
		others = append(others, readAsync(t.Context(), r, int64(i+100)))
	}
	var held []chan struct{}
	for range others {
		held = append(held, await(t, s.started).release)
	}
	if _, _, err := r.FindDetail(t.Context(), 999); err != nil || s.loads.Load() != loaders || s.primary.Load() != 2 {
		t.Fatal("too many loaders", s.loads.Load(), err)
	}
	close(call.release)
	for _, ch := range held {
		close(ch)
	}
	for _, ch := range append(pending, others...) {
		if res := await(t, ch); res.err != nil || !res.found {
			t.Fatal(res)
		}
	}
	limit := newLimit(1)
	release, err := limit.acquire(t.Context(), r.stop)
	if err != nil {
		t.Fatal(err)
	}
	suspended, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	for range totalWaiters - 1 {
		wg.Go(func() {
			done, err := limit.acquire(suspended, r.stop)
			if err == nil {
				done()
			}
		})
	}
	end := time.Now().Add(time.Second)
	for len(limit.admitted) != totalWaiters && time.Now().Before(end) {
		time.Sleep(time.Millisecond)
	}
	if _, err := limit.acquire(t.Context(), r.stop); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("unbounded fallback queue")
	}
	cancel()
	wg.Wait()
	release()
	if len(limit.admitted) != 0 {
		t.Fatal("fallback permits leaked")
	}
}

func TestL1ResidencyBytesHighCardinalityAndExpiry(t *testing.T) {
	for _, count := range []int{1000, 10000} {
		var shards [shardCount]shard
		now := time.Now()
		for i := 1; i <= count; i++ {
			k := key{namespace: "one", id: int64(i), version: Version{VideoRevision: 1}}
			shards[i%shardCount].put(k, make([]byte, 8192), now)
		}
		total, n := 0, 0
		for i := range shards {
			s := &shards[i]
			n += len(s.table)
			total += s.bytes
		}
		if n != min(count, maxEntries) || total != n*8192 || total > maxBytes {
			t.Fatal(n, total)
		}
		k := key{namespace: "one", id: int64(count), version: Version{VideoRevision: 1}}
		sh := &shards[count%shardCount]
		if sh.get(k, now) == nil || sh.get(k, now.Add(time.Minute)) != nil {
			t.Fatal("residency expiry")
		}
		sh.put(k, make([]byte, maxItem+1), now)
		if sh.get(k, now) != nil {
			t.Fatal("unbounded snapshot")
		}
		sh.put(k, []byte("one"), now)
		k.namespace = "restored"
		if sh.get(k, now) != nil {
			t.Fatal("restore picked up old namespace")
		}
	}
}

func TestSlowShadowCannotDelayOrCancelStrictReaders(t *testing.T) {
	s := &source{started: make(chan call, 2)}
	s.revision.Store(1)
	r := New(s, s, Settings{Mode: "shadow", Namespace: "test", Percent: 100}, nil)
	app, err := host.New(host.Plan{Units: []host.Unit{r.Unit()}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	result := await(t, readAsync(ctx, r, 41))
	if !result.found || result.err != nil {
		t.Fatal(result)
	}
	call := await(t, s.started)
	cancel()
	if call.ctx.Err() != nil {
		t.Fatal("shadow inherited anonymous request lifetime")
	}
	result.row["uploaderInfo"].(map[string]any)["personal"] = true
	close(call.release)
}

func TestShadowCopiesOnlyBoundedPublicDigests(t *testing.T) {
	one := map[string]any{"videoId": int64(1), "uploaderInfo": map[string]any{"name": "first"}}
	before, ok := publicDigest(one)
	if !ok {
		t.Fatal("public row not accepted")
	}
	one["uploaderInfo"].(map[string]any)["name"] = "second"
	after, ok := publicDigest(one)
	if !ok || after == before {
		t.Fatal("changed public row reused the old digest")
	}
	if _, ok := publicDigest(map[string]any{"huge": string(make([]byte, maxItem+1))}); ok {
		t.Fatal("oversize shadow allocated a snapshot")
	}
}

type evictionObserver struct {
	telemetry.Observer
	bytes      atomic.Int64
	canceled   atomic.Int64
	superseded atomic.Int64
}

func (o *evictionObserver) Record(_ context.Context, s telemetry.Sample) {
	switch s.Outcome {
	case "wait_canceled":
		o.canceled.Add(1)
	case "superseded":
		o.superseded.Add(1)
	}
}
func (o *evictionObserver) Add(_ context.Context, n int64, attrs ...telemetry.Attr) {
	if len(attrs) == 1 && attrs[0] == (telemetry.Attr{Name: "counter", Value: "video.detail.evicted_bytes"}) {
		o.bytes.Add(n)
	}
}
func TestEvictedBackingStorageIsCountedOnce(t *testing.T) {
	o := new(evictionObserver)
	r := New(nil, nil, Settings{}, o)
	sh := &r.shards[0]
	now := time.Now()
	k := key{id: 16, version: Version{VideoRevision: 1}}
	raw := make([]byte, 20, 64)
	sh.put(k, raw, now)
	k.version.VideoRevision++
	if sh.get(k, now) != nil {
		t.Fatal("old version found")
	}
	sh.put(k, raw, now)
	sh.get(k, now.Add(time.Minute))
	r.recordEvictions(t.Context(), sh)
	r.recordEvictions(t.Context(), sh)
	if o.bytes.Load() != 128 {
		t.Fatal(o.bytes.Load())
	}
}
