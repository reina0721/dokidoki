package broker

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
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
// and NATS brokers via contracts/infra/pool.EpochPool while transparently re-attaching
// active subscriptions before draining old generations.
type DynamicBroker struct {
	baseCfg  Settings
	gate     dependency.Gate
	topology storage.Router

	pool *pool.EpochPool[*Broker]

	swapMu     sync.Mutex
	attachMu   sync.RWMutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()

	subMu     sync.Mutex
	nextSubID uint64
	subs      map[uint64]*trackedSub
}

// NewDynamic constructs a topology-aware DynamicBroker without performing I/O or spawning goroutines.
func NewDynamic(cfg Settings, gate dependency.Gate, topology storage.Router) *DynamicBroker {
	if cfg.Driver == "" {
		cfg.Driver = DriverMemory
	}
	swapCtx, swapCancel := context.WithCancel(context.Background())
	return &DynamicBroker{
		baseCfg:  cfg,
		gate:     gate,
		topology: topology,
		pool: pool.New[*Broker](pool.Options{
			Slot:         storage.RolePubSub,
			Scope:        "pubsub",
			DrainTimeout: defaultDrainTimeout,
		}),
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
		subs:       make(map[uint64]*trackedSub),
	}
}

func closeBrokerFn(b *Broker) func(context.Context) error {
	return func(ctx context.Context) error {
		if b == nil {
			return nil
		}
		return b.Close(ctx)
	}
}

// Open activates the initial broker generation from storage.topology (or zero-config memory default)
// and subscribes to RolePubSub updates.
func (d *DynamicBroker) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.pool.Quiescing() {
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
		if d.pool.Quiescing() {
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
	lease, err := d.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Value().Publish(ctx, channel, payload)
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
	if d.pool.Quiescing() {
		d.attachMu.RUnlock()
		return nil, ErrClosed
	}
	curBroker, _, ok := d.pool.Peek()
	if !ok || curBroker == nil {
		d.attachMu.RUnlock()
		return nil, ErrNotInitialized
	}
	rawUnsub, err := curBroker.Subscribe(ctx, channel, handler)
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
	d.unsubscribe()
	d.swapCancel()

	d.swapMu.Lock()
	d.attachMu.Lock()
	curBroker, _, _ := d.pool.Peek()

	d.subMu.Lock()
	allSubs := make([]*trackedSub, 0, len(d.subs))
	for id, ts := range d.subs {
		allSubs = append(allSubs, ts)
		delete(d.subs, id)
	}
	d.subMu.Unlock()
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

	var errs []error
	if err := d.pool.Quiesce(ctx); err != nil {
		errs = append(errs, err)
	}
	if curBroker != nil {
		if err := curBroker.Quiesce(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and releases every active and draining broker connection.
func (d *DynamicBroker) Close(ctx context.Context) error {
	quiesceErr := d.Quiesce(ctx)
	closeCtx := ctx
	if closeCtx == nil || closeCtx.Err() != nil {
		var cancel context.CancelFunc
		closeCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	return errors.Join(quiesceErr, d.pool.Close(closeCtx))
}

// SlotStatuses reports live active generation and draining diagnostics for RolePubSub.
func (d *DynamicBroker) SlotStatuses() []storage.SlotStatus {
	fallback := d.baseCfg.Driver
	if fallback == "" {
		fallback = DriverMemory
	}
	return []storage.SlotStatus{d.pool.Status(fallback)}
}

func (d *DynamicBroker) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if d.pool.Quiescing() {
		return storage.PreparedTopology{}, ErrClosed
	}
	ep, ok := top.ResolveRole(storage.RolePubSub)
	targetCfg, storeID, reportedDriver, err := d.resolveTarget(ep, ok)
	if err != nil {
		d.pool.RecordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	fp := brokerFingerprint(storeID, reportedDriver, targetCfg)
	if d.pool.MatchesFingerprint(fp) {
		return storage.PreparedTopology{}, nil
	}

	nextBroker := New(targetCfg, d.gate)
	if err := nextBroker.Open(ctx); err != nil {
		d.pool.RecordSwapError(err)
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return storage.PreparedTopology{}, errors.Join(err, nextBroker.Close(closeCtx))
	}

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			d.swapMu.Lock()
			defer d.swapMu.Unlock()
			attachCtx, cancel := context.WithTimeout(d.swapCtx, defaultSwapTimeout)
			defer cancel()
			if err := d.attachAndSwapLocked(attachCtx, storeID, reportedDriver, fp, nextBroker); err == nil {
				committed.Store(true)
			}
		},
		Release: func() {
			if !committed.Load() {
				closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				// Release uncommitted broker candidate on aborted prepare.
				_ = nextBroker.Close(closeCtx)
				cancel()
			}
		},
	}, nil
}

func (d *DynamicBroker) onTopologyChanged(top storage.Topology) {
	if d.pool.Quiescing() {
		return
	}
	ctx, cancel := context.WithTimeout(d.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RolePubSub)
	// Swap errors are already recorded on d.pool via RecordSwapError inside applyTarget.
	_ = d.applyTarget(ctx, ep, ok)
}

func (d *DynamicBroker) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool) error {
	d.swapMu.Lock()
	defer d.swapMu.Unlock()
	if d.pool.Quiescing() {
		return ErrClosed
	}

	targetCfg, storeID, reportedDriver, err := d.resolveTarget(ep, fromTopology)
	if err != nil {
		d.pool.RecordSwapError(err)
		return err
	}
	fp := brokerFingerprint(storeID, reportedDriver, targetCfg)
	if d.pool.MatchesFingerprint(fp) {
		return nil
	}

	nextBroker := New(targetCfg, d.gate)
	if err := nextBroker.Open(ctx); err != nil {
		d.pool.RecordSwapError(err)
		return errors.Join(err, nextBroker.Close(context.Background()))
	}
	if err := d.attachAndSwapLocked(ctx, storeID, reportedDriver, fp, nextBroker); err != nil {
		return errors.Join(err, nextBroker.Close(context.Background()))
	}
	return nil
}

func (d *DynamicBroker) attachAndSwapLocked(ctx context.Context, storeID, reportedDriver, fp string, nextBroker *Broker) error {
	d.attachMu.Lock()
	if d.pool.Quiescing() {
		d.attachMu.Unlock()
		return ErrClosed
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
			d.pool.RecordSwapError(subErr)
			return subErr
		}
		attached = append(attached, attachedPair{ts: ts, newUnsub: newUnsub})
	}

	if _, swapErr := d.pool.Swap(storeID, reportedDriver, fp, nextBroker, closeBrokerFn(nextBroker)); swapErr != nil {
		for _, pair := range attached {
			pair.newUnsub()
		}
		d.attachMu.Unlock()
		return swapErr
	}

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

	var timeout time.Duration
	if strings.TrimSpace(ep.Timeout) != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout)); err == nil && d > 0 {
			timeout = d
		}
	}
	maxPool := int(ep.MaxPoolSize)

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
		mode := storage.ResolveTLSMode(ep)
		var (
			tlsCfg    = base.TLSConfig
			tlsDigest string
		)
		if mode != storage.TLSModeDisable {
			lowerAddr := strings.ToLower(addr)
			isTLSURI := strings.HasPrefix(lowerAddr, "rediss://") || strings.HasPrefix(lowerAddr, "valkeys://")
			forceTLS := isTLSURI || mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull
			built, _, tlsErr := storage.BuildClientTLSConfig(ep, extractNATSHost(addr), forceTLS)
			if tlsErr != nil {
				return Settings{}, "", "", fmt.Errorf("pubsub: redis tls config: %w", tlsErr)
			}
			tlsCfg = built
		} else {
			tlsCfg = nil
		}
		tlsDigest = string(mode) + "|" + ep.TLSCA + "|" + ep.TLSCert + "|" + strconv.FormatBool(tlsCfg != nil)
		return Settings{
			Driver:        DriverRedis,
			Addr:          addr,
			Username:      strings.TrimSpace(ep.Username),
			Password:      pw,
			DB:            db,
			ChannelPrefix: prefix,
			MaxPoolSize:   maxPool,
			Timeout:       timeout,
			TLSConfig:     tlsCfg,
			TLSDigest:     tlsDigest,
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
		mode := storage.ResolveTLSMode(ep)
		var (
			tlsCfg    = base.TLSConfig
			tlsDigest string
		)
		if mode != storage.TLSModeDisable {
			lowerAddr := strings.ToLower(addr)
			forceTLS := strings.HasPrefix(lowerAddr, "tls://") || strings.HasPrefix(lowerAddr, "nats+tls://") || mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull
			built, _, tlsErr := storage.BuildClientTLSConfig(ep, extractNATSHost(addr), forceTLS)
			if tlsErr != nil {
				return Settings{}, "", "", fmt.Errorf("pubsub: nats tls config: %w", tlsErr)
			}
			tlsCfg = built
		} else {
			tlsCfg = nil
		}
		tlsDigest = string(mode) + "|" + ep.TLSCA + "|" + ep.TLSCert + "|" + strconv.FormatBool(tlsCfg != nil)
		return Settings{
			Driver:        DriverNATS,
			Addr:          addr,
			Username:      strings.TrimSpace(ep.Username),
			Password:      pw,
			ChannelPrefix: prefix,
			MaxPoolSize:   maxPool,
			Timeout:       timeout,
			TLSConfig:     tlsCfg,
			TLSDigest:     tlsDigest,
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
		cfg.Username,
		cfg.Password,
		strconv.Itoa(cfg.DB),
		cfg.ChannelPrefix,
		strconv.Itoa(cfg.MaxPoolSize),
		cfg.Timeout.String(),
		cfg.TLSDigest,
	}, "\x00")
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

func (d *DynamicBroker) acquire() (*pool.PinnedLease[*Broker], error) {
	lease, err := d.pool.Acquire()
	if err != nil {
		if errors.Is(err, pool.ErrNotInitialized) {
			return nil, ErrNotInitialized
		}
		return nil, ErrClosed
	}
	return lease, nil
}
