package broker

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

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	DriverValkey        = "valkey"
	defaultSwapTimeout  = 10 * time.Second
	defaultDrainTimeout = 15 * time.Second
	defaultMemStoreID   = "memory-default"
	envBrokerStoreID    = "env-pubsub"
)

var _ realtime.Broker = (*DynamicBroker)(nil)

type brokerGen struct {
	gen         uint64
	storeID     string
	driver      string
	fingerprint string
	broker      *Broker

	refs      atomic.Int64
	draining  atomic.Bool
	doneCh    chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

func newBrokerGen(gen uint64, storeID, driver, fp string, b *Broker) *brokerGen {
	return &brokerGen{
		gen:         gen,
		storeID:     storeID,
		driver:      driver,
		fingerprint: fp,
		broker:      b,
		doneCh:      make(chan struct{}),
	}
}

func (g *brokerGen) acquire() bool {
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

func (g *brokerGen) release() {
	if g == nil {
		return
	}
	if g.refs.Add(-1) == 0 && g.draining.Load() {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *brokerGen) startDrain() {
	if g == nil {
		return
	}
	g.draining.Store(true)
	if g.refs.Load() == 0 {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *brokerGen) closeBroker(ctx context.Context) error {
	if g == nil || g.broker == nil {
		return nil
	}
	g.closeOnce.Do(func() {
		g.closeErr = g.broker.Close(ctx)
	})
	return g.closeErr
}

type trackedSub struct {
	id      uint64
	channel string
	handler func(ctx context.Context, payload []byte)

	mu     sync.Mutex
	closed bool
	unsub  func()
}

func (ts *trackedSub) isClosed() bool {
	ts.mu.Lock()
	c := ts.closed
	ts.mu.Unlock()
	return c
}

// DynamicBroker manages live topology-driven hot-swapping across memory, Redis/Valkey,
// and NATS brokers while transparently re-attaching active subscriptions before draining old generations.
type DynamicBroker struct {
	baseCfg  Settings
	gate     dependency.Gate
	topology storage.Router

	active    atomic.Pointer[brokerGen]
	closed    atomic.Bool
	quiescing atomic.Bool

	swapMu     sync.Mutex
	attachMu   sync.RWMutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()

	subMu     sync.Mutex
	nextSubID uint64
	subs      map[uint64]*trackedSub

	statusMu      sync.RWMutex
	nextGen       uint64
	draining      map[uint64]*brokerGen
	lastSwapError string
	lastSwapAt    int64

	drainWG  sync.WaitGroup
	stopCh   chan struct{}
	stopOnce sync.Once
}

// NewDynamic constructs a topology-aware DynamicBroker without performing I/O or spawning goroutines.
func NewDynamic(cfg Settings, gate dependency.Gate, topology storage.Router) *DynamicBroker {
	if cfg.Driver == "" {
		cfg.Driver = DriverMemory
	}
	swapCtx, swapCancel := context.WithCancel(context.Background())
	return &DynamicBroker{
		baseCfg:    cfg,
		gate:       gate,
		topology:   topology,
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
		subs:       make(map[uint64]*trackedSub),
		draining:   make(map[uint64]*brokerGen),
		stopCh:     make(chan struct{}),
	}
}

// Open activates the initial broker generation from storage.topology (or zero-config memory default)
// and subscribes to RolePubSub updates (preferring pre-publication SubscribePrepare).
func (d *DynamicBroker) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.closed.Load() || d.quiescing.Load() {
		return ErrClosed
	}

	var (
		ep     storage.Endpoint
		hasTop bool
		unsub  func()
	)
	if d.topology != nil {
		if pr, ok := d.topology.(storage.PreparingRouter); ok {
			top, u, err := pr.SubscribePrepare(d.prepareTopology)
			if err != nil {
				return err
			}
			unsub = u
			ep, hasTop = top.ResolveRole(storage.RolePubSub)
		} else {
			ep, hasTop = d.topology.ResolveRole(storage.RolePubSub)
		}
	}
	if err := d.applyTarget(ctx, ep, hasTop); err != nil {
		if unsub != nil {
			unsub()
		}
		return err
	}

	if d.topology != nil {
		if unsub == nil {
			unsub = d.topology.Subscribe(d.onTopologyChanged)
		}
		d.unsubMu.Lock()
		if d.closed.Load() || d.quiescing.Load() {
			d.unsubMu.Unlock()
			unsub()
		} else {
			d.unsub = unsub
			d.unsubMu.Unlock()
		}
	}
	return nil
}

// Publish sends payload to channel on the currently active broker generation.
func (d *DynamicBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if channel == "" {
		return ErrInvalidChannel
	}
	g, err := d.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.broker.Publish(ctx, channel, payload)
}

// Subscribe registers handler on channel and tracks it for automatic re-attachment across broker hot-swaps.
func (d *DynamicBroker) Subscribe(ctx context.Context, channel string, handler func(ctx context.Context, payload []byte)) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if channel == "" {
		return nil, ErrInvalidChannel
	}
	if handler == nil {
		return nil, ErrInvalidHandler
	}

	d.attachMu.RLock()
	if d.quiescing.Load() || d.closed.Load() {
		d.attachMu.RUnlock()
		return nil, ErrClosed
	}
	g := d.active.Load()
	if g == nil {
		d.attachMu.RUnlock()
		return nil, ErrNotInitialized
	}
	rawUnsub, err := g.broker.Subscribe(ctx, channel, handler)
	if err != nil {
		d.attachMu.RUnlock()
		return nil, err
	}
	d.subMu.Lock()
	d.nextSubID++
	id := d.nextSubID
	ts := &trackedSub{
		id:      id,
		channel: channel,
		handler: handler,
		unsub:   rawUnsub,
	}
	d.subs[id] = ts
	d.subMu.Unlock()
	d.attachMu.RUnlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			d.subMu.Lock()
			delete(d.subs, id)
			d.subMu.Unlock()

			ts.mu.Lock()
			ts.closed = true
			fn := ts.unsub
			ts.unsub = nil
			ts.mu.Unlock()
			if fn != nil {
				fn()
			}
		})
	}, nil
}

// Quiesce unsubscribes from topology updates, stops new publishes/subscriptions,
// cancels active subscribers, and waits for in-flight handlers and draining brokers to settle.
func (d *DynamicBroker) Quiesce(ctx context.Context) error {
	d.quiescing.Store(true)
	d.unsubscribe()
	d.swapCancel()

	d.swapMu.Lock()
	d.attachMu.Lock()
	d.closed.Store(true)

	d.subMu.Lock()
	allSubs := make([]*trackedSub, 0, len(d.subs))
	for id, ts := range d.subs {
		allSubs = append(allSubs, ts)
		delete(d.subs, id)
	}
	d.subMu.Unlock()

	gens := d.snapshotGenerationsLocked()
	d.attachMu.Unlock()
	d.swapMu.Unlock()

	for _, ts := range allSubs {
		ts.mu.Lock()
		ts.closed = true
		fn := ts.unsub
		ts.unsub = nil
		ts.mu.Unlock()
		if fn != nil {
			fn()
		}
	}

	for _, g := range gens {
		g.startDrain()
	}

	var errs []error
	for _, g := range gens {
		if err := g.broker.Quiesce(ctx); err != nil {
			errs = append(errs, err)
		}
		select {
		case <-g.doneCh:
		case <-ctx.Done():
			errs = append(errs, ctx.Err())
		}
	}
	if err := d.waitDrainWorkers(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and releases every active and draining broker connection.
func (d *DynamicBroker) Close(ctx context.Context) error {
	quiesceErr := d.Quiesce(ctx)

	d.swapMu.Lock()
	gens := d.snapshotGenerationsLocked()
	d.active.Store(nil)
	d.statusMu.Lock()
	clear(d.draining)
	d.statusMu.Unlock()
	d.swapMu.Unlock()

	d.stopOnce.Do(func() { close(d.stopCh) })
	_ = d.waitDrainWorkers(ctx) // Drain workers exit on stopCh during shutdown.

	closeCtx := ctx
	if closeCtx == nil || closeCtx.Err() != nil {
		var cancel context.CancelFunc
		closeCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}

	var errs []error
	if quiesceErr != nil {
		errs = append(errs, quiesceErr)
	}
	for _, g := range gens {
		if err := g.closeBroker(closeCtx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SlotStatuses reports live active generation and draining diagnostics for RolePubSub.
func (d *DynamicBroker) SlotStatuses() []storage.SlotStatus {
	cur := d.active.Load()
	d.statusMu.RLock()
	st := storage.SlotStatus{
		Slot:                storage.RolePubSub,
		Scope:               "pubsub",
		DrainingGenerations: len(d.draining),
		LastSwapError:       d.lastSwapError,
		LastSwapAt:          d.lastSwapAt,
	}
	d.statusMu.RUnlock()
	if cur != nil {
		st.StoreID = cur.storeID
		st.Driver = cur.driver
		st.ActiveGeneration = cur.gen
	} else {
		st.Driver = d.baseCfg.Driver
		if st.Driver == "" {
			st.Driver = DriverMemory
		}
	}
	return []storage.SlotStatus{st}
}

func (d *DynamicBroker) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if d.quiescing.Load() || d.closed.Load() {
		return storage.PreparedTopology{}, ErrClosed
	}
	ep, ok := top.ResolveRole(storage.RolePubSub)
	targetCfg, storeID, reportedDriver, err := d.resolveTarget(ep, ok)
	if err != nil {
		d.recordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	fp := brokerFingerprint(storeID, reportedDriver, targetCfg)
	if cur := d.active.Load(); cur != nil && cur.fingerprint == fp {
		return storage.PreparedTopology{}, nil
	}

	nextBroker := New(targetCfg, d.gate)
	if err := nextBroker.Open(ctx); err != nil {
		d.recordSwapError(err)
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return storage.PreparedTopology{}, errors.Join(err, nextBroker.Close(closeCtx))
	}

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			d.swapMu.Lock()
			defer d.swapMu.Unlock()
			d.attachMu.Lock()
			if d.quiescing.Load() || d.closed.Load() {
				d.attachMu.Unlock()
				return
			}
			d.subMu.Lock()
			snapshot := make([]*trackedSub, 0, len(d.subs))
			for _, ts := range d.subs {
				if !ts.isClosed() {
					snapshot = append(snapshot, ts)
				}
			}
			d.subMu.Unlock()

			attachCtx, cancel := context.WithTimeout(d.swapCtx, defaultSwapTimeout)
			defer cancel()
			type attachedPair struct {
				ts       *trackedSub
				newUnsub func()
			}
			attached := make([]attachedPair, 0, len(snapshot))
			for _, ts := range snapshot {
				newUnsub, subErr := nextBroker.Subscribe(attachCtx, ts.channel, ts.handler)
				if subErr != nil {
					for _, pair := range attached {
						pair.newUnsub()
					}
					d.attachMu.Unlock()
					d.recordSwapError(subErr)
					return
				}
				attached = append(attached, attachedPair{ts: ts, newUnsub: newUnsub})
			}

			d.statusMu.Lock()
			d.nextGen++
			genID := d.nextGen
			d.lastSwapError = ""
			d.lastSwapAt = time.Now().UnixMilli()
			d.statusMu.Unlock()

			nextGen := newBrokerGen(genID, storeID, reportedDriver, fp, nextBroker)
			prev := d.active.Swap(nextGen)
			committed.Store(true)

			var toCancel []func()
			for _, pair := range attached {
				pair.ts.mu.Lock()
				if pair.ts.closed {
					toCancel = append(toCancel, pair.newUnsub)
				} else {
					if pair.ts.unsub != nil {
						toCancel = append(toCancel, pair.ts.unsub)
					}
					pair.ts.unsub = pair.newUnsub
				}
				pair.ts.mu.Unlock()
			}
			d.attachMu.Unlock()

			for _, fn := range toCancel {
				fn()
			}
			if prev != nil {
				d.scheduleDrain(prev)
			}
		},
		Release: func() {
			if !committed.Load() {
				closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = nextBroker.Close(closeCtx) // Aborted candidate topology; release warmed broker cleanly.
				cancel()
			}
		},
	}, nil
}

func (d *DynamicBroker) onTopologyChanged(top storage.Topology) {
	if d.quiescing.Load() || d.closed.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(d.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RolePubSub)
	_ = d.applyTarget(ctx, ep, ok) // Swap failures are recorded in SlotStatus while preserving the active generation.
}

func (d *DynamicBroker) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool) error {
	d.swapMu.Lock()
	defer d.swapMu.Unlock()
	if d.quiescing.Load() || d.closed.Load() {
		return ErrClosed
	}

	targetCfg, storeID, reportedDriver, err := d.resolveTarget(ep, fromTopology)
	if err != nil {
		d.recordSwapError(err)
		return err
	}
	fp := brokerFingerprint(storeID, reportedDriver, targetCfg)
	if cur := d.active.Load(); cur != nil && cur.fingerprint == fp {
		return nil
	}

	nextBroker := New(targetCfg, d.gate)
	if err := nextBroker.Open(ctx); err != nil {
		d.recordSwapError(err)
		return errors.Join(err, nextBroker.Close(context.Background()))
	}

	// Re-attach all live subscriptions onto the new broker BEFORE closing the old broker.
	d.attachMu.Lock()
	if d.quiescing.Load() || d.closed.Load() {
		d.attachMu.Unlock()
		return errors.Join(ErrClosed, nextBroker.Close(context.Background()))
	}

	d.subMu.Lock()
	snapshot := make([]*trackedSub, 0, len(d.subs))
	for _, ts := range d.subs {
		if !ts.isClosed() {
			snapshot = append(snapshot, ts)
		}
	}
	d.subMu.Unlock()

	type attachedPair struct {
		ts       *trackedSub
		newUnsub func()
	}
	attached := make([]attachedPair, 0, len(snapshot))
	for _, ts := range snapshot {
		newUnsub, subErr := nextBroker.Subscribe(ctx, ts.channel, ts.handler)
		if subErr != nil {
			for _, pair := range attached {
				pair.newUnsub()
			}
			d.attachMu.Unlock()
			d.recordSwapError(subErr)
			return errors.Join(subErr, nextBroker.Close(context.Background()))
		}
		attached = append(attached, attachedPair{ts: ts, newUnsub: newUnsub})
	}

	d.statusMu.Lock()
	d.nextGen++
	genID := d.nextGen
	d.lastSwapError = ""
	d.lastSwapAt = time.Now().UnixMilli()
	d.statusMu.Unlock()

	nextGen := newBrokerGen(genID, storeID, reportedDriver, fp, nextBroker)
	prev := d.active.Swap(nextGen)

	var toCancel []func()
	for _, pair := range attached {
		pair.ts.mu.Lock()
		if pair.ts.closed {
			toCancel = append(toCancel, pair.newUnsub)
		} else {
			if pair.ts.unsub != nil {
				toCancel = append(toCancel, pair.ts.unsub)
			}
			pair.ts.unsub = pair.newUnsub
		}
		pair.ts.mu.Unlock()
	}
	d.attachMu.Unlock()

	for _, fn := range toCancel {
		fn()
	}

	if prev != nil {
		d.scheduleDrain(prev)
	}
	return nil
}

func (d *DynamicBroker) resolveTarget(ep storage.Endpoint, fromTopology bool) (Settings, string, string, error) {
	if fromTopology {
		return resolveEndpointSettings(ep, d.baseCfg)
	}
	cfg := d.baseCfg
	if cfg.Driver == "" {
		cfg.Driver = DriverMemory
	}
	storeID := defaultMemStoreID
	if cfg.Driver != DriverMemory {
		storeID = envBrokerStoreID
	}
	return cfg, storeID, cfg.Driver, nil
}

func resolveEndpointSettings(ep storage.Endpoint, base Settings) (Settings, string, string, error) {
	driver := strings.ToLower(strings.TrimSpace(ep.Driver))
	if driver == "" {
		driver = DriverMemory
	}
	storeID := strings.TrimSpace(ep.ID)
	if storeID == "" {
		storeID = driver
	}
	prefix := base.ChannelPrefix
	if ep.Options != nil {
		if v := strings.TrimSpace(ep.Options["channelPrefix"]); v != "" {
			prefix = v
		} else if v := strings.TrimSpace(ep.Options["prefix"]); v != "" {
			prefix = v
		}
	}

	switch driver {
	case DriverMemory, "inmemory":
		return Settings{
			Driver:        DriverMemory,
			ChannelPrefix: prefix,
		}, storeID, DriverMemory, nil
	case DriverRedis, DriverValkey:
		addr := strings.TrimSpace(ep.URI)
		if addr == "" && ep.Options != nil {
			addr = strings.TrimSpace(ep.Options["addr"])
		}
		if addr == "" {
			addr = base.Addr
		}
		db := base.DB
		dbRaw := strings.TrimSpace(ep.Database)
		if dbRaw == "" && ep.Options != nil {
			dbRaw = strings.TrimSpace(ep.Options["db"])
		}
		if dbRaw != "" {
			parsed, err := strconv.Atoi(dbRaw)
			if err != nil || parsed < 0 {
				return Settings{}, "", "", fmt.Errorf("pubsub: invalid redis db %q", dbRaw)
			}
			db = parsed
		}
		pw := ep.Password
		if pw == "" {
			pw = base.Password
		}
		return Settings{
			Driver:        DriverRedis,
			Addr:          addr,
			Password:      pw,
			DB:            db,
			ChannelPrefix: prefix,
		}, storeID, driver, nil
	case DriverNATS:
		addr := strings.TrimSpace(ep.URI)
		if addr == "" && ep.Options != nil {
			addr = strings.TrimSpace(ep.Options["addr"])
		}
		if addr == "" {
			addr = base.Addr
		}
		pw := ep.Password
		if pw == "" && ep.Options != nil {
			pw = strings.TrimSpace(ep.Options["token"])
		}
		if pw == "" {
			pw = base.Password
		}
		return Settings{
			Driver:        DriverNATS,
			Addr:          addr,
			Password:      pw,
			ChannelPrefix: prefix,
		}, storeID, DriverNATS, nil
	default:
		return Settings{}, "", "", fmt.Errorf("%w: %q", ErrUnknownDriver, ep.Driver)
	}
}

func brokerFingerprint(storeID, reportedDriver string, cfg Settings) string {
	return strings.Join([]string{
		storeID,
		reportedDriver,
		cfg.Driver,
		cfg.Addr,
		cfg.Password,
		strconv.Itoa(cfg.DB),
		cfg.ChannelPrefix,
	}, "\x00")
}

func (d *DynamicBroker) scheduleDrain(old *brokerGen) {
	old.startDrain()
	if old.refs.Load() == 0 {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = old.closeBroker(closeCtx) // Drained broker generation has zero active publishes; close immediately.
		cancel()
		return
	}
	d.statusMu.Lock()
	d.draining[old.gen] = old
	d.statusMu.Unlock()

	d.drainWG.Add(1)
	go func() {
		defer d.drainWG.Done()
		timer := time.NewTimer(defaultDrainTimeout)
		defer timer.Stop()
		select {
		case <-old.doneCh:
		case <-d.stopCh:
		case <-timer.C:
		}
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = old.closeBroker(closeCtx) // Drained broker generation closed after in-flight publishes settled.
		cancel()
		d.statusMu.Lock()
		delete(d.draining, old.gen)
		d.statusMu.Unlock()
	}()
}

func (d *DynamicBroker) snapshotGenerationsLocked() []*brokerGen {
	var gens []*brokerGen
	if cur := d.active.Load(); cur != nil {
		gens = append(gens, cur)
	}
	d.statusMu.RLock()
	for _, g := range d.draining {
		gens = append(gens, g)
	}
	d.statusMu.RUnlock()
	return gens
}

func (d *DynamicBroker) waitDrainWorkers(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		d.drainWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *DynamicBroker) unsubscribe() {
	d.unsubMu.Lock()
	fn := d.unsub
	d.unsub = nil
	d.unsubMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (d *DynamicBroker) recordSwapError(err error) {
	d.statusMu.Lock()
	d.lastSwapError = err.Error()
	d.lastSwapAt = time.Now().UnixMilli()
	d.statusMu.Unlock()
}

func (d *DynamicBroker) acquire() (*brokerGen, error) {
	for {
		if d.closed.Load() || d.quiescing.Load() {
			return nil, ErrClosed
		}
		g := d.active.Load()
		if g == nil {
			return nil, ErrNotInitialized
		}
		if g.acquire() {
			return g, nil
		}
		runtime.Gosched()
	}
}
