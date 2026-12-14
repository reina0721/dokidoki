package tiered

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/cache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
)

const (
	defaultAsyncQueueSize    = 2048
	defaultL2WriteTimeout    = 1500 * time.Millisecond
	l2CircuitFailureTrip     = 5
	l2CircuitCooldownWindow  = 3 * time.Second
)

// Options configures a tiered cache Factory.
type Options struct {
	L1               hotcache.Factory
	Remote           cache.RemoteStore
	Broker           realtime.Broker
	NodeID           string
	AsyncL2Backfill  bool
	AsyncL2QueueSize int
}

type invalidationMessage struct {
	OriginNode string   `json:"originNode"`
	Keys       []string `json:"keys"`
}

type backfillTask struct {
	key   string
	value []byte
	ttl   time.Duration
}

// Factory implements contracts/infra/cache.TieredFactory with non-blocking asynchronous L2
// backfill and fast consecutive-error L2 circuit bypass so multi-hop serial Redis RTTs
// never stall foreground HTTP responses.
type Factory struct {
	nodeID    string
	l1        hotcache.Factory
	remote    cache.RemoteStore
	broker    realtime.Broker
	asyncMode bool

	subCtx    context.Context
	subCancel context.CancelFunc

	backfillCh chan backfillTask
	workerOnce sync.Once
	workerWG   sync.WaitGroup

	l2Failures      atomic.Int64
	l2OpenUntilNano atomic.Int64

	mu     sync.Mutex
	closed bool
	unsubs []func()
}

// NewFactory creates a new L1+L2+invalidation tiered cache factory without spawning goroutines.
func NewFactory(opts Options) *Factory {
	nodeID := opts.NodeID
	if nodeID == "" {
		nodeID = generateNodeID()
	}
	qSize := opts.AsyncL2QueueSize
	if qSize <= 0 {
		qSize = defaultAsyncQueueSize
	}
	subCtx, subCancel := context.WithCancel(context.Background())
	var bCh chan backfillTask
	if opts.AsyncL2Backfill {
		bCh = make(chan backfillTask, qSize)
	}
	return &Factory{
		nodeID:     nodeID,
		l1:         opts.L1,
		remote:     opts.Remote,
		broker:     opts.Broker,
		asyncMode:  opts.AsyncL2Backfill,
		subCtx:     subCtx,
		subCancel:  subCancel,
		backfillCh: bCh,
	}
}

// StartWorker launches the bounded background L2 backfill consumer during host lifecycle Init.
func (f *Factory) StartWorker() {
	if !f.asyncMode || f.backfillCh == nil || f.remote == nil {
		return
	}
	f.workerOnce.Do(func() {
		f.workerWG.Add(1)
		go func() {
			defer f.workerWG.Done()
			for {
				select {
				case <-f.subCtx.Done():
					f.drainPendingBackfills()
					return
				case task := <-f.backfillCh:
					f.execRemoteSet(task)
				}
			}
		}()
	})
}

func (f *Factory) drainPendingBackfills() {
	for {
		select {
		case task := <-f.backfillCh:
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			_ = f.remote.Set(ctx, task.key, task.value, task.ttl)
			cancel()
		default:
			return
		}
	}
}

func (f *Factory) execRemoteSet(task backfillTask) {
	if f.remote == nil || f.l2CircuitOpen() {
		return
	}
	ctx, cancel := context.WithTimeout(f.subCtx, defaultL2WriteTimeout)
	err := f.remote.Set(ctx, task.key, task.value, task.ttl)
	cancel()
	f.recordL2Outcome(err)
}

func (f *Factory) l2CircuitOpen() bool {
	until := f.l2OpenUntilNano.Load()
	return until > 0 && time.Now().UnixNano() < until
}

func (f *Factory) recordL2Outcome(err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		if f.l2Failures.Load() != 0 {
			f.l2Failures.Store(0)
			f.l2OpenUntilNano.Store(0)
		}
		return
	}
	if f.l2Failures.Add(1) >= l2CircuitFailureTrip {
		f.l2OpenUntilNano.Store(time.Now().Add(l2CircuitCooldownWindow).UnixNano())
	}
}

func generateNodeID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(raw[:])
}

func invalidationChannel(namespace string) string {
	return "cache:inv:" + namespace
}

// Namespace opens an isolated L1+L2 cache namespace subscribed to cross-node invalidations.
func (f *Factory) Namespace(name string, maxEntries int, defaultTTL time.Duration) (cache.TieredNamespace, error) {
	if name == "" || maxEntries <= 0 {
		return nil, hotcache.ErrInvalidSpec
	}
	var l1NS hotcache.Namespace
	if f.l1 != nil {
		var err error
		l1NS, err = f.l1.Namespace(hotcache.Spec{
			Name:       name,
			MaxEntries: maxEntries,
			DefaultTTL: defaultTTL,
		})
		if err != nil {
			return nil, err
		}
	}

	ns := &namespace{
		factory:    f,
		name:       name,
		nodeID:     f.nodeID,
		defaultTTL: defaultTTL,
		l1:         l1NS,
		remote:     f.remote,
		broker:     f.broker,
	}

	if f.broker != nil && l1NS != nil {
		f.mu.Lock()
		isClosed := f.closed
		f.mu.Unlock()
		if !isClosed {
			unsub, err := f.broker.Subscribe(f.subCtx, invalidationChannel(name), ns.onInvalidation)
			if err == nil && unsub != nil {
				f.mu.Lock()
				if f.closed {
					f.mu.Unlock()
					unsub()
				} else {
					f.unsubs = append(f.unsubs, unsub)
					f.mu.Unlock()
				}
			}
		}
	}
	return ns, nil
}

// Close unsubscribes all active cross-node invalidation channels and drains the async L2 backfill worker.
func (f *Factory) Close(ctx context.Context) error {
	f.subCancel()
	f.mu.Lock()
	f.closed = true
	unsubs := f.unsubs
	f.unsubs = nil
	f.mu.Unlock()
	for _, unsub := range unsubs {
		unsub()
	}

	done := make(chan struct{})
	go func() {
		f.workerWG.Wait()
		close(done)
	}()
	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type namespace struct {
	factory    *Factory
	name       string
	nodeID     string
	defaultTTL time.Duration
	l1         hotcache.Namespace
	remote     cache.RemoteStore
	broker     realtime.Broker
}

func (n *namespace) remoteKey(key string) string {
	return n.name + ":" + key
}

func (n *namespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) ([]byte, time.Duration, error)) ([]byte, error) {
	if n.l1 != nil {
		val, err := hotcache.GetOrLoadWithTTL(ctx, n.l1, key, func(loadCtx context.Context) ([]byte, time.Duration, error) {
			return n.loadFromL2OrOrigin(loadCtx, key, load)
		})
		if err != nil {
			return nil, err
		}
		return bytes.Clone(val), nil
	}
	val, _, err := n.loadFromL2OrOrigin(ctx, key, load)
	if err != nil {
		return nil, err
	}
	return bytes.Clone(val), nil
}

func (n *namespace) loadFromL2OrOrigin(ctx context.Context, key string, load func(context.Context) ([]byte, time.Duration, error)) ([]byte, time.Duration, error) {
	l2GetFailed := false
	if n.remote != nil && !n.factory.l2CircuitOpen() {
		val, hit, err := n.remote.Get(ctx, n.remoteKey(key))
		n.factory.recordL2Outcome(err)
		if err != nil {
			l2GetFailed = true
		} else if hit {
			return bytes.Clone(val), n.defaultTTL, nil
		}
	}
	val, ttl, err := load(ctx)
	if err != nil {
		return nil, 0, err
	}
	cloned := bytes.Clone(val)
	effTTL := ttl
	if effTTL == 0 {
		effTTL = n.defaultTTL
	}
	if n.remote != nil && effTTL > 0 && !l2GetFailed && !n.factory.l2CircuitOpen() {
		rKey := n.remoteKey(key)
		if n.factory.asyncMode && n.factory.backfillCh != nil {
			n.factory.StartWorker()
			select {
			case n.factory.backfillCh <- backfillTask{key: rKey, value: cloned, ttl: effTTL}:
			default:
				// Bounded non-blocking drop under extreme burst; L1 still serves locally.
			}
		} else {
			setErr := n.remote.Set(ctx, rKey, cloned, effTTL)
			n.factory.recordL2Outcome(setErr)
		}
	}
	return cloned, ttl, nil
}

func (n *namespace) Invalidate(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	if n.l1 != nil {
		for _, k := range keys {
			n.l1.Delete(k)
		}
	}

	// Execute L2 deletion and cross-node pubsub invalidation concurrently in one RTT window.
	var (
		wg     sync.WaitGroup
		delErr error
		pubErr error
	)
	if n.remote != nil {
		rKeys := make([]string, len(keys))
		for i, k := range keys {
			rKeys[i] = n.remoteKey(k)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			delErr = n.remote.Delete(ctx, rKeys...)
			n.factory.recordL2Outcome(delErr)
		}()
	}
	if n.broker != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, mErr := json.Marshal(invalidationMessage{
				OriginNode: n.nodeID,
				Keys:       keys,
			})
			if mErr != nil {
				pubErr = mErr
				return
			}
			pubErr = n.broker.Publish(ctx, invalidationChannel(n.name), raw)
		}()
	}
	wg.Wait()
	return errors.Join(delErr, pubErr)
}

func (n *namespace) onInvalidation(_ context.Context, payload []byte) {
	if n.l1 == nil {
		return
	}
	var msg invalidationMessage
	if err := json.Unmarshal(payload, &msg); err != nil {
		return
	}
	if msg.OriginNode == n.nodeID {
		return
	}
	for _, k := range msg.Keys {
		n.l1.Delete(k)
	}
}
