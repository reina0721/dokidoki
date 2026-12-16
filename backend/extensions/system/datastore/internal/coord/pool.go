package coord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	defaultWarmupTimeout     = 25 * time.Second
	defaultDrainTimeout      = 30 * time.Second
	defaultCloseTimeout      = 5 * time.Second
	defaultFreezeParkTimeout = 2 * time.Second
)

// Options configures a Coordinator instance.
type Options struct {
	Topology          storageport.Router
	Clock             clock.Source
	Logger            *slog.Logger
	Drivers           *DriverCollection
	Schemas           *SchemaCollection
	DrainTimeout      time.Duration
	WarmupBudget      time.Duration
	FreezeParkTimeout time.Duration
}

type generationResources struct {
	primary  datastoreport.Backend
	replicas []replicaBackend
}

// poolGeneration represents one opened physical datastore.Backend (plus optional StoragePool
// read replicas) backed by contracts/infra/pool.Handle for lock-free reference counting.
type poolGeneration struct {
	gen      uint64
	poolSpec storageport.ResolvedPool
	endpoint storageport.Endpoint
	backend  datastoreport.Backend
	replicas []replicaBackend
	handle   *pool.Handle[*generationResources]
}

func newPoolGeneration(gen uint64, poolSpec storageport.ResolvedPool, backend datastoreport.Backend, replicas []replicaBackend) *poolGeneration {
	ep := poolSpec.Primary.Clone()
	if poolSpec.PoolID == "" {
		poolSpec.PoolID = ep.ID
	}
	res := &generationResources{
		primary:  backend,
		replicas: slices.Clone(replicas),
	}
	closeFn := func(ctx context.Context) error {
		var errs []error
		if backend != nil {
			if err := backend.Close(ctx); err != nil {
				errs = append(errs, err)
			}
		}
		for _, rep := range replicas {
			if rep.backend != nil {
				if err := rep.backend.Close(ctx); err != nil {
					errs = append(errs, err)
				}
			}
		}
		return errors.Join(errs...)
	}
	return &poolGeneration{
		gen:      gen,
		poolSpec: poolSpec,
		endpoint: ep,
		backend:  backend,
		replicas: slices.Clone(replicas),
		handle:   pool.NewHandle(gen, ep.ID, ep.Driver, poolSpec.PoolID, res, closeFn),
	}
}

// acquire atomically checks !draining and increments refs via contracts/infra/pool.Handle.
func (g *poolGeneration) acquire() bool {
	return g != nil && g.handle.TryAcquire()
}

// release decrements refs and signals Done() once draining && refs == 0.
func (g *poolGeneration) release() {
	if g != nil {
		g.handle.Release()
	}
}

// startDrain forbids new acquisitions and closes Done() immediately if refs == 0.
func (g *poolGeneration) startDrain() {
	if g != nil {
		g.handle.StartDrain()
	}
}

func (g *poolGeneration) closeBackend(ctx context.Context) error {
	if g == nil || g.handle == nil {
		return nil
	}
	return g.handle.CloseResource(ctx)
}

// scopeSlot holds the active EpochPool pointer, write-freeze barrier, and swap
// diagnostics for one owning extension scope.
type scopeSlot struct {
	owner            string
	coord            *Coordinator
	active           atomic.Pointer[poolGeneration]
	publication      *sync.RWMutex
	closed           atomic.Bool
	freezeCount      atomic.Int32
	writeFrozen      atomic.Bool
	remoteFrozenHint atomic.Bool
	inFlightW        atomic.Int64
	lastWriteMs      atomic.Int64
	writeZeroCh      chan struct{}
	proxy            *proxyStore

	freezeMu              sync.Mutex
	remoteFreezeToken     string
	remoteFreezeStoreID   string
	remoteFreezeExpiresAt int64
	freezeWakeCh          chan struct{}

	mu            sync.RWMutex
	scope         spi.ConsumerScope
	slotName      string
	draining      map[uint64]struct{}
	lastSwapError string
	lastSwapAt    int64
}

func newScopeSlot(scope spi.ConsumerScope, owner string) *scopeSlot {
	s := &scopeSlot{
		owner:        owner,
		scope:        scope,
		slotName:     "datastore",
		writeZeroCh:  make(chan struct{}, 1),
		freezeWakeCh: make(chan struct{}),
		draining:     map[uint64]struct{}{},
	}
	s.proxy = &proxyStore{owner: owner, slot: s}
	return s
}

// generation cannot observe a partially published set of scope bindings.
func (s *scopeSlot) generation() *poolGeneration {
	if s.publication == nil {
		return s.active.Load()
	}
	s.publication.RLock()
	g := s.active.Load()
	s.publication.RUnlock()
	return g
}

func (s *scopeSlot) acquire() (*poolGeneration, error) {
	for {
		if s.closed.Load() {
			return nil, datastoreport.ErrUnavailable
		}
		g := s.generation()
		if g == nil {
			return nil, datastoreport.ErrUnavailable
		}
		if g.acquire() {
			return g, nil
		}
		// Active generation just entered draining during a concurrent swap;
		// retry so we pick up the newly swapped generation without dropping ops.
		runtime.Gosched()
	}
}

func (s *scopeSlot) nowMillis() int64 {
	if s.coord != nil {
		return s.coord.now().UnixMilli()
	}
	return time.Now().UTC().UnixMilli()
}

func (s *scopeSlot) freezeParkWindow() time.Duration {
	if s.coord != nil && s.coord.freezeParkTimeout > 0 {
		return s.coord.freezeParkTimeout
	}
	return defaultFreezeParkTimeout
}

func (s *scopeSlot) wakeFreezeWaiters() {
	s.freezeMu.Lock()
	close(s.freezeWakeCh)
	s.freezeWakeCh = make(chan struct{})
	s.freezeMu.Unlock()
}

func (s *scopeSlot) remoteFreezeState(nowMs int64) (bool, chan struct{}) {
	if !s.remoteFrozenHint.Load() {
		return false, nil
	}
	s.freezeMu.Lock()
	defer s.freezeMu.Unlock()
	if s.remoteFreezeToken == "" || s.remoteFreezeStoreID == "" || (s.remoteFreezeExpiresAt > 0 && nowMs >= s.remoteFreezeExpiresAt) {
		s.remoteFreezeToken = ""
		s.remoteFreezeStoreID = ""
		s.remoteFreezeExpiresAt = 0
		s.remoteFrozenHint.Store(false)
		return false, nil
	}
	g := s.active.Load()
	if g == nil || (g.endpoint.ID != s.remoteFreezeStoreID && g.poolSpec.PoolID != s.remoteFreezeStoreID) {
		return false, nil
	}
	return true, s.freezeWakeCh
}

func (s *scopeSlot) setRemoteFreeze(ctx context.Context, token, sourceStoreID string, expiresAt int64) error {
	s.freezeMu.Lock()
	s.remoteFreezeToken = token
	s.remoteFreezeStoreID = sourceStoreID
	s.remoteFreezeExpiresAt = expiresAt
	active := token != "" && sourceStoreID != "" && (expiresAt <= 0 || expiresAt > s.nowMillis())
	s.remoteFrozenHint.Store(active)
	close(s.freezeWakeCh)
	s.freezeWakeCh = make(chan struct{})
	s.freezeMu.Unlock()

	if !active || s.freezeCount.Load() > 0 {
		return nil
	}
	if g := s.active.Load(); g == nil || (g.endpoint.ID != sourceStoreID && g.poolSpec.PoolID != sourceStoreID) {
		return nil
	}
	for s.inFlightW.Load() > 0 {
		if g := s.active.Load(); g == nil || (g.endpoint.ID != sourceStoreID && g.poolSpec.PoolID != sourceStoreID) {
			return nil
		}
		select {
		case <-s.writeZeroCh:
		case <-time.After(5 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (s *scopeSlot) beginWrite(ctx context.Context) error {
	if s.writeFrozen.Load() {
		return datastoreport.ErrWriteFrozen
	}
	if !s.remoteFrozenHint.Load() {
		s.inFlightW.Add(1)
		if !s.writeFrozen.Load() && !s.remoteFrozenHint.Load() {
			return nil
		}
		s.endWrite()
	}

	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(s.freezeParkWindow())
	defer timer.Stop()

	for {
		if s.writeFrozen.Load() {
			return datastoreport.ErrWriteFrozen
		}
		if s.closed.Load() {
			return datastoreport.ErrUnavailable
		}
		frozen, waitCh := s.remoteFreezeState(s.nowMillis())
		if !frozen {
			s.inFlightW.Add(1)
			if s.writeFrozen.Load() {
				s.endWrite()
				return datastoreport.ErrWriteFrozen
			}
			if stillFrozen, _ := s.remoteFreezeState(s.nowMillis()); !stillFrozen {
				return nil
			}
			s.endWrite()
			continue
		}
		select {
		case <-waitCh:
		case <-timer.C:
			return datastoreport.ErrWriteFrozen
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *scopeSlot) endWrite() {
	if s.inFlightW.Add(-1) == 0 && (s.writeFrozen.Load() || s.remoteFrozenHint.Load()) {
		select {
		case s.writeZeroCh <- struct{}{}:
		default:
		}
	}
}

// freezeWrites blocks new writes on this scope and waits for all in-flight
// writes (including active transactions) to finish.
func (s *scopeSlot) freezeWrites(ctx context.Context) error {
	if s.freezeCount.Add(1) == 1 {
		s.writeFrozen.Store(true)
	}
	for s.inFlightW.Load() > 0 {
		select {
		case <-s.writeZeroCh:
		case <-ctx.Done():
			s.unfreezeWrites()
			return ctx.Err()
		}
	}
	return nil
}

func (s *scopeSlot) unfreezeWrites() {
	if s.freezeCount.Add(-1) <= 0 {
		s.freezeCount.Store(0)
		s.writeFrozen.Store(false)
	}
}

func (s *scopeSlot) snapshotScope() spi.ConsumerScope {
	s.mu.RLock()
	sc := s.scope
	s.mu.RUnlock()
	return sc
}

func (s *scopeSlot) mergeScope(sc spi.ConsumerScope) {
	s.mu.Lock()
	if s.scope.ManifestID == "" && sc.ManifestID != "" {
		s.scope.ManifestID = sc.ManifestID
	}
	if s.scope.UnitID == "" && sc.UnitID != "" {
		s.scope.UnitID = sc.UnitID
	}
	if s.scope.Group == "" && sc.Group != "" {
		s.scope.Group = sc.Group
	}
	s.mu.Unlock()
}

func (s *scopeSlot) recordSwapSuccess(slotName string, atMillis int64) {
	s.mu.Lock()
	if slotName != "" {
		s.slotName = slotName
	}
	s.lastSwapError = ""
	s.lastSwapAt = atMillis
	s.mu.Unlock()
}

func (s *scopeSlot) recordSwapError(err error, atMillis int64) {
	s.mu.Lock()
	if err != nil {
		s.lastSwapError = err.Error()
	}
	s.lastSwapAt = atMillis
	s.mu.Unlock()
}

func (s *scopeSlot) addDraining(gen uint64) {
	s.mu.Lock()
	s.draining[gen] = struct{}{}
	s.mu.Unlock()
}

func (s *scopeSlot) removeDraining(gen uint64) {
	s.mu.Lock()
	delete(s.draining, gen)
	s.mu.Unlock()
}

func (s *scopeSlot) status() storageport.SlotStatus {
	g := s.active.Load()
	s.mu.RLock()
	st := storageport.SlotStatus{
		Slot:                s.slotName,
		Scope:               s.owner,
		DrainingGenerations: len(s.draining),
		LastSwapError:       s.lastSwapError,
		LastSwapAt:          s.lastSwapAt,
	}
	s.mu.RUnlock()
	if g != nil {
		st.StoreID = g.endpoint.ID
		st.Driver = g.endpoint.Driver
		st.ActiveGeneration = g.gen
	}
	return st
}

// Coordinator orchestrates deduplicated physical DataStore pools, zero-downtime
// topology hot-swaps, scoped proxies, readiness probes, and live migrations.
type Coordinator struct {
	router            storageport.Router
	clock             clock.Source
	logger            *slog.Logger
	drivers           *DriverCollection
	schemas           *SchemaCollection
	drainTimeout      time.Duration
	warmupBudget      time.Duration
	closeTimeout      time.Duration
	freezeParkTimeout time.Duration

	migrator *DataMigrator
	health   *healthTracker

	nextGen          atomic.Uint64
	initialized      atomic.Bool
	quiescing        atomic.Bool
	admissionStopped atomic.Bool

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubOnce sync.Once
	unsubMu   sync.Mutex
	unsubFn   func()

	stopOnce sync.Once
	stopCh   chan struct{}
	drainWG  sync.WaitGroup

	mu            sync.RWMutex
	slots         map[string]*scopeSlot
	activeByStore map[string]*poolGeneration
	drainingGens  map[uint64]*poolGeneration
	frozenSchemas []ScopedSchema
}

// New constructs a Coordinator without performing I/O.
func New(opts Options) *Coordinator {
	drainTimeout := opts.DrainTimeout
	if drainTimeout <= 0 {
		drainTimeout = defaultDrainTimeout
	}
	warmupBudget := opts.WarmupBudget
	if warmupBudget <= 0 {
		warmupBudget = defaultWarmupTimeout
	}
	freezeParkTimeout := opts.FreezeParkTimeout
	if freezeParkTimeout <= 0 {
		freezeParkTimeout = defaultFreezeParkTimeout
	}
	drivers := opts.Drivers
	if drivers == nil {
		drivers = NewDriverCollection()
	}
	schemas := opts.Schemas
	if schemas == nil {
		schemas = NewSchemaCollection()
	}
	swapCtx, swapCancel := context.WithCancel(context.Background())
	c := &Coordinator{
		router:            opts.Topology,
		clock:             opts.Clock,
		logger:            opts.Logger,
		drivers:           drivers,
		schemas:           schemas,
		drainTimeout:      drainTimeout,
		warmupBudget:      warmupBudget,
		closeTimeout:      defaultCloseTimeout,
		freezeParkTimeout: freezeParkTimeout,
		swapCtx:       swapCtx,
		swapCancel:    swapCancel,
		stopCh:        make(chan struct{}),
		slots:         map[string]*scopeSlot{},
		activeByStore: map[string]*poolGeneration{},
		drainingGens:  map[uint64]*poolGeneration{},
		health:        newHealthTracker(),
	}
	c.migrator = newDataMigrator(c)
	return c
}

// Migrator returns the live cross-engine MigrationExecutor backed by this coordinator.
func (c *Coordinator) Migrator() storageport.MigrationExecutor {
	return c.migrator
}

func (c *Coordinator) now() time.Time {
	return clock.Now(c.clock).UTC()
}

func (c *Coordinator) logWarn(msg string, args ...any) {
	if c.logger != nil {
		c.logger.Warn(msg, args...)
	}
}

func (c *Coordinator) getOrCreateSlot(scope spi.ConsumerScope) *scopeSlot {
	owner := scopeOwner(scope)
	c.mu.Lock()
	defer c.mu.Unlock()
	slot, ok := c.slots[owner]
	if !ok {
		slot = newScopeSlot(scope, owner)
		slot.coord = c
		slot.publication = &c.mu
		if c.admissionStopped.Load() {
			slot.closed.Store(true)
		}
		c.slots[owner] = slot
		return slot
	}
	slot.mergeScope(scope)
	return slot
}

// BindStore binds a consumer-scoped hot-swappable datastore.Store handle.
// Performs zero I/O so it is safe to call during extension registration.
func (c *Coordinator) BindStore(scope spi.ConsumerScope) (datastoreport.Store, error) {
	slot := c.getOrCreateSlot(scope)
	return slot.proxy, nil
}

// ActiveStores returns all active bound stores sorted deterministically by owner.
func (c *Coordinator) ActiveStores() []datastoreport.Store {
	c.mu.RLock()
	owners := slices.Sorted(maps.Keys(c.slots))
	out := make([]datastoreport.Store, 0, len(owners))
	for _, owner := range owners {
		slot := c.slots[owner]
		if slot.active.Load() != nil {
			out = append(out, slot.proxy)
		}
	}
	c.mu.RUnlock()
	return out
}

// StoreForScope returns the scoped datastore.Store for scope, initializing its
// pool on demand if Init has already completed.
func (c *Coordinator) StoreForScope(scope spi.ConsumerScope) (datastoreport.Store, error) {
	owner := scopeOwner(scope)
	c.mu.RLock()
	existing := c.slots[owner]
	c.mu.RUnlock()
	if existing != nil {
		existing.mergeScope(scope)
		if existing.active.Load() != nil || !c.initialized.Load() {
			return existing.proxy, nil
		}
	}
	if !c.initialized.Load() {
		return c.BindStore(scope)
	}

	c.swapMu.Lock()
	defer c.swapMu.Unlock()
	if c.quiescing.Load() || c.admissionStopped.Load() {
		return nil, datastoreport.ErrUnavailable
	}
	slot := c.getOrCreateSlot(scope)
	if slot.active.Load() != nil {
		return slot.proxy, nil
	}
	top := c.router.Snapshot()
	rp, slotName, err := resolveScopePool(top, slot.snapshotScope())
	if err != nil {
		return nil, err
	}
	gen, err := c.ensureGenerationLocked(c.swapCtx, rp, []*scopeSlot{slot})
	if err != nil {
		return nil, err
	}
	slot.active.Store(gen)
	slot.mu.Lock()
	slot.slotName = slotName
	slot.mu.Unlock()
	c.mu.Lock()
	c.activeByStore[rp.PoolID] = gen
	c.mu.Unlock()
	return slot.proxy, nil
}

// Init opens deduplicated physical pools for all bound scopes and schemas,
// prepares collections, executes seeds in deterministic order, and subscribes
// to live Topology updates.
func (c *Coordinator) Init(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
	if c.router == nil {
		return errors.New("datastore coordinator requires storage.topology router")
	}
	if res != nil {
		if err := res.Defer("datastore-pools", c.Close); err != nil {
			return err
		}
	}

	c.drivers.freeze()
	orderedSchemas := c.schemas.Freeze()

	c.mu.Lock()
	c.frozenSchemas = orderedSchemas
	c.mu.Unlock()

	for _, sc := range orderedSchemas {
		c.getOrCreateSlot(sc.Scope)
	}

	c.swapMu.Lock()
	defer c.swapMu.Unlock()

	var top storageport.Topology
	var unsub func()
	if router, ok := c.router.(storageport.PreparingRouter); ok {
		var err error
		top, unsub, err = router.SubscribePrepare(c.prepareTopology)
		if err != nil {
			return err
		}
	} else {
		unsub = c.router.Subscribe(c.onTopologyChanged)
		top = c.router.Snapshot()
	}
	var unsubFreeze func()
	var initialFreeze storageport.WriteFreeze
	if freezeRouter, ok := c.router.(storageport.WriteFreezeRouter); ok {
		initialFreeze, unsubFreeze = freezeRouter.SubscribeWriteFreeze(c.applyWriteFreeze)
	}
	c.unsubMu.Lock()
	c.unsubFn = func() {
		if unsubFreeze != nil {
			unsubFreeze()
		}
		if unsub != nil {
			unsub()
		}
	}
	c.unsubMu.Unlock()
	c.health.syncTopology(top, c.now().UnixMilli())

	c.mu.RLock()
	owners := slices.Sorted(maps.Keys(c.slots))
	slots := make([]*scopeSlot, 0, len(owners))
	for _, owner := range owners {
		slots = append(slots, c.slots[owner])
	}
	c.mu.RUnlock()

	type resolvedSlot struct {
		slot     *scopeSlot
		rp       storageport.ResolvedPool
		slotName string
	}
	resolved := make([]resolvedSlot, 0, len(slots))
	byPoolID := map[string]storageport.ResolvedPool{}
	for _, slot := range slots {
		rp, slotName, err := resolveScopePool(top, slot.snapshotScope())
		if err != nil {
			return fmt.Errorf("datastore scope %q: %w", slot.owner, err)
		}
		resolved = append(resolved, resolvedSlot{slot: slot, rp: rp, slotName: slotName})
		byPoolID[rp.PoolID] = rp
	}

	opened := map[string]*poolGeneration{}
	for _, poolID := range slices.Sorted(maps.Keys(byPoolID)) {
		rp := byPoolID[poolID]
		gen, err := c.openAndPing(ctx, rp)
		if err != nil {
			return err
		}
		opened[poolID] = gen
		c.mu.Lock()
		c.activeByStore[poolID] = gen
		c.mu.Unlock()
	}

	for _, r := range resolved {
		gen := opened[r.rp.PoolID]
		r.slot.active.Store(gen)
		r.slot.mu.Lock()
		r.slot.slotName = r.slotName
		r.slot.mu.Unlock()
	}

	// Ensure all declarative collections before running any Seed callbacks.
	for _, id := range slices.Sorted(maps.Keys(opened)) {
		var members []*scopeSlot
		for _, item := range resolved {
			if item.rp.PoolID == id {
				members = append(members, item.slot)
			}
		}
		if err := c.ensureSchemasForSlots(ctx, opened[id].backend, members); err != nil {
			return fmt.Errorf("prepare store %q: %w", id, err)
		}
	}

	// Run schema Seed callbacks in deterministic (Order, Suborder, ID) order.
	for _, sc := range orderedSchemas {
		if sc.Spec.Seed == nil {
			continue
		}
		owner := scopeOwner(sc.Scope)
		c.mu.RLock()
		slot := c.slots[owner]
		c.mu.RUnlock()
		if err := sc.Spec.Seed(ctx, slot.proxy); err != nil {
			return fmt.Errorf("datastore schema %q seed: %w", sc.Spec.ID, err)
		}
	}

	if initialFreeze.Active(c.now().UnixMilli()) {
		if err := c.applyWriteFreeze(ctx, initialFreeze); err != nil {
			return err
		}
	}

	c.initialized.Store(true)
	return nil
}

func (c *Coordinator) applyWriteFreeze(ctx context.Context, freeze storageport.WriteFreeze) error {
	nowMs := c.now().UnixMilli()
	active := freeze.Active(nowMs)
	top := c.router.Snapshot()

	c.mu.RLock()
	owners := slices.Sorted(maps.Keys(c.slots))
	slots := make([]*scopeSlot, 0, len(owners))
	for _, owner := range owners {
		slots = append(slots, c.slots[owner])
	}
	c.mu.RUnlock()

	if !active {
		for _, slot := range slots {
			if err := slot.setRemoteFreeze(ctx, "", "", 0); err != nil {
				return err
			}
		}
		return nil
	}

	sharedSet := make(map[string]bool, len(freeze.SharedOwners))
	for _, o := range freeze.SharedOwners {
		sharedSet[o] = true
	}

	for _, slot := range slots {
		matches := sharedSet[slot.owner] || scopeMatchesTarget(top, slot.snapshotScope(), freeze.ScopeKind, freeze.Target)
		if matches {
			if err := slot.setRemoteFreeze(ctx, freeze.Token, freeze.SourceStoreID, freeze.ExpiresAt); err != nil {
				return err
			}
		} else {
			if err := slot.setRemoteFreeze(ctx, "", "", 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Coordinator) unsubscribe() {
	c.unsubOnce.Do(func() {
		c.unsubMu.Lock()
		fn := c.unsubFn
		c.unsubFn = nil
		c.unsubMu.Unlock()
		if fn != nil {
			fn()
		}
	})
}

// Quiesce unsubscribes from topology updates, stops new admission, and drains
// all in-flight operations across active and draining generations.
func (c *Coordinator) Quiesce(ctx context.Context) error {
	c.quiescing.Store(true)
	c.swapCancel()
	c.unsubscribe()

	// Wait for any in-flight topology hot-swap to finish cleanly.
	c.swapMu.Lock()
	c.stopAdmissionLocked()
	gens := c.snapshotAllGenerationsLocked()
	c.swapMu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}

	var errs []error
	for _, g := range gens {
		select {
		case <-g.handle.Done():
		case <-ctx.Done():
			errs = append(errs, fmt.Errorf("datastore generation %d (%s) still draining: %w", g.gen, g.endpoint.ID, ctx.Err()))
		}
	}
	if err := c.waitDrainWorkers(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Close ensures admission is stopped, drains remaining work, and closes every
// active or draining physical Backend exactly once.
func (c *Coordinator) Close(ctx context.Context) error {
	c.quiescing.Store(true)
	c.swapCancel()
	c.unsubscribe()

	c.swapMu.Lock()
	c.stopAdmissionLocked()
	gens := c.snapshotAllGenerationsLocked()
	c.mu.Lock()
	clear(c.activeByStore)
	clear(c.drainingGens)
	c.mu.Unlock()
	c.swapMu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}

	// Signal background drain workers that shutdown is underway.
	c.stopOnce.Do(func() { close(c.stopCh) })

	for _, g := range gens {
		select {
		case <-g.handle.Done():
		case <-ctx.Done():
		}
	}
	_ = c.waitDrainWorkers(ctx)

	closeCtx := ctx
	if closeCtx == nil || closeCtx.Err() != nil {
		var cancel context.CancelFunc
		closeCtx, cancel = context.WithTimeout(context.Background(), c.closeTimeout)
		defer cancel()
	}

	var errs []error
	for _, g := range gens {
		if err := g.closeBackend(closeCtx); err != nil {
			errs = append(errs, fmt.Errorf("close datastore %q (gen %d): %w", g.endpoint.ID, g.gen, err))
		}
	}
	return errors.Join(errs...)
}

func (c *Coordinator) stopAdmissionLocked() {
	c.admissionStopped.Store(true)
	c.mu.RLock()
	for _, slot := range c.slots {
		slot.closed.Store(true)
		slot.active.Store(nil)
	}
	c.mu.RUnlock()
}

func (c *Coordinator) snapshotAllGenerationsLocked() []*poolGeneration {
	seen := map[uint64]*poolGeneration{}
	c.mu.RLock()
	for _, g := range c.activeByStore {
		if g != nil {
			seen[g.gen] = g
		}
	}
	for _, g := range c.drainingGens {
		if g != nil {
			seen[g.gen] = g
		}
	}
	for _, slot := range c.slots {
		if g := slot.active.Load(); g != nil {
			seen[g.gen] = g
		}
	}
	c.mu.RUnlock()

	ids := slices.Sorted(maps.Keys(seen))
	out := make([]*poolGeneration, 0, len(ids))
	for _, id := range ids {
		out = append(out, seen[id])
	}
	return out
}

func (c *Coordinator) waitDrainWorkers(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		c.drainWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Probe verifies live connectivity across all active DataStore generations.
func (c *Coordinator) Probe(ctx context.Context) error {
	c.mu.RLock()
	owners := slices.Sorted(maps.Keys(c.slots))
	slots := make([]*scopeSlot, 0, len(owners))
	for _, owner := range owners {
		slots = append(slots, c.slots[owner])
	}
	c.mu.RUnlock()

	if len(slots) == 0 {
		return nil
	}

	checked := map[uint64]bool{}
	var errs []error
	for _, slot := range slots {
		gen, err := slot.acquire()
		if err != nil {
			errs = append(errs, fmt.Errorf("datastore scope %q unavailable: %w", slot.owner, err))
			continue
		}
		if checked[gen.gen] {
			gen.release()
			continue
		}
		checked[gen.gen] = true
		pingErr := gen.backend.Ping(ctx)
		gen.release()
		if pingErr != nil {
			errs = append(errs, fmt.Errorf("datastore %q (gen %d) ping failed: %w", gen.endpoint.ID, gen.gen, pingErr))
		}
	}
	return errors.Join(errs...)
}

// SlotStatuses returns deterministic runtime generation and swap status for all bound scopes.
func (c *Coordinator) SlotStatuses() []storageport.SlotStatus {
	c.mu.RLock()
	owners := slices.Sorted(maps.Keys(c.slots))
	out := make([]storageport.SlotStatus, 0, len(owners))
	for _, owner := range owners {
		out = append(out, c.slots[owner].status())
	}
	c.mu.RUnlock()
	return out
}

// ensureGenerationLocked reuses an active matching generation or opens, pings,
// and ensures all SchemaSpecs for targetSlots on a brand-new generation.
func (c *Coordinator) ensureGenerationLocked(ctx context.Context, rp storageport.ResolvedPool, targetSlots []*scopeSlot) (*poolGeneration, error) {
	if rp.PoolID == "" {
		rp.PoolID = rp.Primary.ID
	}
	c.mu.RLock()
	existing := c.activeByStore[rp.PoolID]
	c.mu.RUnlock()

	if existing != nil && !existing.handle.Draining() && resolvedPoolEqual(existing.poolSpec, rp) {
		if existing.acquire() {
			err := existing.backend.Ping(ctx)
			if err == nil {
				err = c.ensureSchemasForSlots(ctx, existing.backend, targetSlots)
			}
			existing.release()
			if err != nil {
				return nil, err
			}
			return existing, nil
		}
	}

	gen, err := c.openAndPing(ctx, rp)
	if err != nil {
		return nil, err
	}
	if err := c.ensureSchemasForSlots(ctx, gen.backend, targetSlots); err != nil {
		closeCtx, cancel := context.WithTimeout(context.Background(), c.closeTimeout)
		_ = gen.closeBackend(closeCtx)
		cancel()
		return nil, err
	}
	return gen, nil
}

func (c *Coordinator) openSingleBackend(ctx context.Context, ep storageport.Endpoint) (datastoreport.Backend, error) {
	plugin, ok := c.drivers.Lookup(ep.Driver)
	if !ok {
		return nil, fmt.Errorf("datastore driver %q is not registered for store %q", ep.Driver, ep.ID)
	}
	backend, err := plugin.Open(ctx, ep.Clone())
	if err != nil {
		return nil, fmt.Errorf("open datastore %q (%s): %w", ep.ID, ep.Driver, err)
	}
	if backend == nil {
		return nil, fmt.Errorf("datastore driver %q returned nil backend for store %q", ep.Driver, ep.ID)
	}
	started := time.Now()
	if err := backend.Ping(ctx); err != nil {
		c.health.record(ep, time.Since(started), err, c.now().UnixMilli(), false)
		closeCtx, cancel := context.WithTimeout(context.Background(), c.closeTimeout)
		_ = backend.Close(closeCtx) // best-effort close of unhealthy backend while returning primary Ping error
		cancel()
		return nil, fmt.Errorf("ping datastore %q (%s): %w", ep.ID, ep.Driver, err)
	}
	c.health.record(ep, time.Since(started), nil, c.now().UnixMilli(), false)
	return backend, nil
}

func (c *Coordinator) openAndPing(ctx context.Context, rp storageport.ResolvedPool) (*poolGeneration, error) {
	if rp.PoolID == "" {
		rp.PoolID = rp.Primary.ID
	}
	primaryBackend, err := c.openSingleBackend(ctx, rp.Primary)
	if err != nil {
		return nil, err
	}
	var replicas []replicaBackend
	for _, repEP := range rp.ReadReplicas {
		if endpointEqual(repEP, rp.Primary) {
			continue
		}
		repBackend, repErr := c.openSingleBackend(ctx, repEP)
		if repErr != nil {
			// Degraded read replicas are skipped during pool open rather than taking down primary traffic.
			c.logWarn("datastore read replica unavailable during open; falling back to primary",
				"poolId", rp.PoolID, "replicaId", repEP.ID, "error", repErr)
			continue
		}
		replicas = append(replicas, replicaBackend{endpoint: repEP.Clone(), backend: repBackend})
	}
	return newPoolGeneration(c.nextGen.Add(1), rp, primaryBackend, replicas), nil
}

func (c *Coordinator) ensureSchemasForSlots(ctx context.Context, backend datastoreport.Backend, targetSlots []*scopeSlot) error {
	owners := make(map[string]bool, len(targetSlots))
	for _, slot := range targetSlots {
		owners[slot.owner] = true
	}
	schemas := c.schemaList()
	for _, sc := range schemas {
		for _, colSpec := range sc.Spec.Collections {
			if colSpec.OwnerField == "" && !owners[scopeOwner(sc.Scope)] {
				continue
			}
			if err := backend.EnsureCollection(ctx, colSpec); err != nil {
				return fmt.Errorf("ensure collection %q for schema %q: %w", colSpec.Name, sc.Spec.ID, err)
			}
		}
	}
	return nil
}

func (c *Coordinator) schemaList() []ScopedSchema {
	c.mu.RLock()
	frozen := c.frozenSchemas
	c.mu.RUnlock()
	if len(frozen) > 0 {
		return frozen
	}
	return c.schemas.Snapshot()
}

func (c *Coordinator) warmupContext(parent context.Context, ep storageport.Endpoint) (context.Context, context.CancelFunc) {
	budget := c.warmupBudget
	if ep.Timeout != "" {
		if d, err := time.ParseDuration(ep.Timeout); err == nil && d > budget {
			budget = d
		}
	}
	return context.WithTimeout(parent, budget)
}

func (c *Coordinator) drainAndCloseGeneration(g *poolGeneration) {
	timer := time.NewTimer(c.drainTimeout)
	defer timer.Stop()

	select {
	case <-g.handle.Done():
	case <-c.stopCh:
		select {
		case <-g.handle.Done():
		case <-timer.C:
		}
	case <-timer.C:
		c.logWarn("datastore generation drain timed out",
			"storeId", g.endpoint.ID, "generation", g.gen, "remainingRefs", g.handle.Refs())
	}

	closeCtx, cancel := context.WithTimeout(context.Background(), c.closeTimeout)
	defer cancel()
	if err := g.closeBackend(closeCtx); err != nil {
		c.logWarn("datastore generation close failed",
			"storeId", g.endpoint.ID, "generation", g.gen, "error", err)
	}

	c.mu.Lock()
	delete(c.drainingGens, g.gen)
	for _, slot := range c.slots {
		slot.removeDraining(g.gen)
	}
	c.mu.Unlock()
}
