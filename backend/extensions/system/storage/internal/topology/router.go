package topology

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

// RouterMutator exposes controlled atomic topology mutation to system.storage.sync
// and system.storage.manager without letting arbitrary consumers replace the topology.
type RouterMutator interface {
	ApplyContext(ctx context.Context, next storageport.Topology) error
	PersistAndApply(ctx context.Context, next storageport.Topology, persist func() (bool, error)) error
	ApplyWriteFreeze(ctx context.Context, freeze storageport.WriteFreeze) error
	BootstrapConfigStoreID() string
	RebindBootstrapConfig(ep storageport.Endpoint) error
	DataDir() string
}

// DynamicRouter is a thread-safe, lock-free-read implementation of storage.Router
// and RouterMutator backed by atomic.Pointer[storage.Topology].
type DynamicRouter struct {
	dataDir string

	bootMu               sync.RWMutex
	bootstrapClusterMode storageport.ClusterMode
	bootstrapConfigID    string
	bootstrapConfigEP    storageport.Endpoint
	hasBootstrapConfig   bool

	current atomic.Pointer[storageport.Topology]

	applyMu       sync.Mutex
	pending       *topologyChange
	preparers     map[uint64]func(context.Context, storageport.Topology) (storageport.PreparedTopology, error)
	nextPrepareID uint64

	freezeMu      sync.Mutex
	currentFreeze storageport.WriteFreeze
	nextFreezeID  uint64
	freezeSubs    map[uint64]func(context.Context, storageport.WriteFreeze) error

	subMu       sync.Mutex
	nextSubID   uint64
	subscribers map[uint64]func(storageport.Topology)
}

var (
	_ storageport.Router            = (*DynamicRouter)(nil)
	_ storageport.WriteFreezeRouter = (*DynamicRouter)(nil)
	_ RouterMutator                 = (*DynamicRouter)(nil)
)

// NewDynamicRouter constructs a DynamicRouter pinned to initial's Tier-0 bootstrap
// cluster mode and ConfigStore endpoint.
func NewDynamicRouter(initial storageport.Topology) *DynamicRouter {
	return NewDynamicRouterWithDataDir(initial, DefaultDataDir)
}

// NewDynamicRouterWithDataDir constructs a DynamicRouter bound to dataDir for bootstrap beacon files.
func NewDynamicRouterWithDataDir(initial storageport.Topology, dataDir string) *DynamicRouter {
	cp := initial.Clone()
	cp.Bindings = normalizeBindings(cp.Bindings)
	if cp.ClusterMode == "" {
		cp.ClusterMode = storageport.ClusterSingleNode
	}
	if cp.Stores == nil {
		cp.Stores = map[string]storageport.Endpoint{}
	}
	cp.CordonedStores = normalizeCordonedStores(cp.CordonedStores, cp.Stores)
	trimmedDir := strings.TrimSpace(dataDir)
	if trimmedDir == "" {
		trimmedDir = DefaultDataDir
	}
	r := &DynamicRouter{
		dataDir:              trimmedDir,
		bootstrapClusterMode: cp.ClusterMode,
		bootstrapConfigID:    cp.Bindings.Config,
		subscribers:          map[uint64]func(storageport.Topology){},
		preparers:            map[uint64]func(context.Context, storageport.Topology) (storageport.PreparedTopology, error){},
		freezeSubs:           map[uint64]func(context.Context, storageport.WriteFreeze) error{},
	}
	if cp.Bindings.Config != "" {
		if ep, ok := cp.Stores[cp.Bindings.Config]; ok {
			r.bootstrapConfigEP = ep.Clone()
			r.hasBootstrapConfig = true
		}
	}
	r.current.Store(&cp)
	return r
}

// NewRouter constructs a DynamicRouter from initial.
func NewRouter(initial storageport.Topology) *DynamicRouter {
	return NewDynamicRouter(initial)
}

func (r *DynamicRouter) load() *storageport.Topology {
	if r == nil {
		return nil
	}
	return r.current.Load()
}

// DataDir returns the local filesystem root directory configured for bootstrap artifacts.
func (r *DynamicRouter) DataDir() string {
	if r == nil || r.dataDir == "" {
		return DefaultDataDir
	}
	return r.dataDir
}

// BootstrapConfigStoreID returns the active Tier-0 bootstrap ConfigStore ID.
func (r *DynamicRouter) BootstrapConfigStoreID() string {
	if r == nil {
		return ""
	}
	r.bootMu.RLock()
	id := r.bootstrapConfigID
	r.bootMu.RUnlock()
	return id
}

// RebindBootstrapConfig updates the pinned ConfigStore endpoint during a controlled
// control-plane store migration after data transfer and bootstrap.json beacon writeback succeed.
func (r *DynamicRouter) RebindBootstrapConfig(ep storageport.Endpoint) error {
	if r == nil || strings.TrimSpace(ep.ID) == "" || strings.TrimSpace(ep.Driver) == "" {
		return storageport.ErrInvalidStorageState
	}
	r.applyMu.Lock()
	defer r.applyMu.Unlock()

	r.bootMu.Lock()
	oldID := r.bootstrapConfigID
	r.bootstrapConfigID = ep.ID
	r.bootstrapConfigEP = ep.Clone()
	r.hasBootstrapConfig = true
	r.bootMu.Unlock()

	cur := r.current.Load()
	if cur != nil {
		next := cur.Clone()
		if next.Stores == nil {
			next.Stores = map[string]storageport.Endpoint{}
		}
		if oldID != "" && oldID != ep.ID {
			refs := next.ReferencedStoreIDs()
			if len(refs[oldID]) <= 1 {
				delete(next.Stores, oldID)
			}
		}
		next.Stores[ep.ID] = ep.Clone()
		next.Bindings.Config = ep.ID
		r.current.Store(&next)
	}
	return nil
}

// ClusterMode returns the immutable Tier-0 process cluster mode.
func (r *DynamicRouter) ClusterMode() storageport.ClusterMode {
	if r == nil || r.bootstrapClusterMode == "" {
		return storageport.ClusterSingleNode
	}
	return r.bootstrapClusterMode
}

// Snapshot returns a deep isolated copy of the active Topology.
func (r *DynamicRouter) Snapshot() storageport.Topology {
	cur := r.load()
	if cur == nil {
		return storageport.Topology{ClusterMode: storageport.ClusterSingleNode}
	}
	return cur.Clone()
}

// Subscribe registers fn to be notified after every accepted topology transition.
// The returned unsubscribe closure is safe to call multiple times.
func (r *DynamicRouter) Subscribe(fn func(storageport.Topology)) func() {
	if r == nil || fn == nil {
		return func() {}
	}
	r.subMu.Lock()
	r.nextSubID++
	id := r.nextSubID
	r.subscribers[id] = fn
	r.subMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			r.subMu.Lock()
			delete(r.subscribers, id)
			r.subMu.Unlock()
		})
	}
}

// ResolveRole resolves a logical infrastructure role from the active topology.
func (r *DynamicRouter) ResolveRole(role string) (storageport.Endpoint, bool) {
	cur := r.load()
	if cur == nil {
		return storageport.Endpoint{}, false
	}
	return cur.ResolveRole(role)
}

// ResolveExtension resolves an extension's physical endpoint from the active topology.
func (r *DynamicRouter) ResolveExtension(manifestID, group string, supported ...storageport.EngineKind) (storageport.Endpoint, error) {
	cur := r.load()
	if cur == nil {
		return storageport.Endpoint{}, storageport.ErrSlotUnbound
	}
	return cur.ResolveExtension(manifestID, group, supported...)
}

// StoresByKind returns all active endpoints matching kind in deterministic ID order.
func (r *DynamicRouter) StoresByKind(kind storageport.EngineKind) []storageport.Endpoint {
	cur := r.load()
	if cur == nil {
		return nil
	}
	return cur.StoresByKind(kind)
}

// RedactedView returns a deterministic credential-redacted view of the active topology.
func (r *DynamicRouter) RedactedView() storageport.TopologyView {
	cur := r.load()
	if cur == nil {
		return storageport.TopologyView{}
	}
	return cur.RedactedView()
}

type topologyChange struct {
	candidate storageport.Topology
	prepared  []storageport.PreparedTopology
}

func (ch *topologyChange) release() {
	for i := len(ch.prepared) - 1; i >= 0; i-- {
		if fn := ch.prepared[i].Release; fn != nil {
			fn()
		}
	}
}

// SubscribePrepare pairs registration with the initial view, leaving no gap
// for a concurrent writer to publish a generation that the host missed.
func (r *DynamicRouter) SubscribePrepare(fn func(context.Context, storageport.Topology) (storageport.PreparedTopology, error)) (storageport.Topology, func(), error) {
	r.applyMu.Lock()
	defer r.applyMu.Unlock()
	if r.pending != nil {
		return storageport.Topology{}, nil, runtimecfg.ErrVersionConflict
	}
	r.nextPrepareID++
	id := r.nextPrepareID
	r.preparers[id] = fn
	return r.Snapshot(), func() {
		r.applyMu.Lock()
		delete(r.preparers, id)
		r.applyMu.Unlock()
	}, nil
}

// SubscribeWriteFreeze registers fn to receive synchronous cross-process write-freeze updates.
func (r *DynamicRouter) SubscribeWriteFreeze(fn func(context.Context, storageport.WriteFreeze) error) (storageport.WriteFreeze, func()) {
	if r == nil || fn == nil {
		return storageport.WriteFreeze{}, func() {}
	}
	r.freezeMu.Lock()
	r.nextFreezeID++
	id := r.nextFreezeID
	r.freezeSubs[id] = fn
	initial := r.currentFreeze.Clone()
	r.freezeMu.Unlock()

	var once sync.Once
	return initial, func() {
		once.Do(func() {
			r.freezeMu.Lock()
			delete(r.freezeSubs, id)
			r.freezeMu.Unlock()
		})
	}
}

// ApplyWriteFreeze synchronously delivers a cross-process write freeze (or clear) to all subscribers.
func (r *DynamicRouter) ApplyWriteFreeze(ctx context.Context, freeze storageport.WriteFreeze) error {
	if r == nil {
		return storageport.ErrInvalidStorageState
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r.freezeMu.Lock()
	r.currentFreeze = freeze.Clone()
	ids := slices.Sorted(maps.Keys(r.freezeSubs))
	cbs := make([]func(context.Context, storageport.WriteFreeze) error, 0, len(ids))
	for _, id := range ids {
		cbs = append(cbs, r.freezeSubs[id])
	}
	r.freezeMu.Unlock()

	for _, cb := range cbs {
		if err := cb(ctx, freeze.Clone()); err != nil {
			return err
		}
	}
	return nil
}

func (r *DynamicRouter) Apply(next storageport.Topology) error {
	return r.ApplyContext(context.Background(), next)
}

func (r *DynamicRouter) ApplyContext(ctx context.Context, next storageport.Topology) error {
	return r.PersistAndApply(ctx, next, nil)
}

// PersistAndApply prepares the complete candidate before persistence. The
// control store may call ApplyContext synchronously with the committed revision.
func (r *DynamicRouter) PersistAndApply(ctx context.Context, next storageport.Topology, persist func() (bool, error)) error {
	if r == nil {
		return storageport.ErrInvalidStorageState
	}
	r.applyMu.Lock()
	defer r.applyMu.Unlock()
	candidate := next.Clone()
	candidate.Bindings = normalizeBindings(candidate.Bindings)
	candidate.CordonedStores = normalizeCordonedStores(candidate.CordonedStores, candidate.Stores)
	if candidate.ClusterMode == "" {
		candidate.ClusterMode = r.bootstrapClusterMode
	}
	if r.bootstrapClusterMode != "" && candidate.ClusterMode != r.bootstrapClusterMode {
		return fmt.Errorf("%w: clusterMode %q cannot replace bootstrap mode %q",
			storageport.ErrBootstrapStoreLock, candidate.ClusterMode, r.bootstrapClusterMode)
	}
	r.bootMu.RLock()
	hasBootCfg := r.hasBootstrapConfig
	bootCfgID := r.bootstrapConfigID
	bootCfgEP := r.bootstrapConfigEP
	r.bootMu.RUnlock()

	if hasBootCfg {
		if candidate.Bindings.Config != bootCfgID {
			return fmt.Errorf("%w: config binding %q cannot replace tier-0 store %q",
				storageport.ErrBootstrapStoreLock, candidate.Bindings.Config, bootCfgID)
		}
		ep, ok := candidate.Stores[bootCfgID]
		if !ok {
			return fmt.Errorf("%w: tier-0 config store %q cannot be removed",
				storageport.ErrBootstrapStoreLock, bootCfgID)
		}
		if !endpointsEqual(ep, bootCfgEP) {
			return fmt.Errorf("%w: tier-0 config store %q endpoint cannot be modified",
				storageport.ErrBootstrapStoreLock, bootCfgID)
		}
	}

	if err := candidate.Validate(); err != nil {
		return err
	}

	if err := validateBindingKinds(candidate); err != nil {
		return err
	}
	cur := r.current.Load()
	if persist != nil {
		if candidate.Version != cur.Version+1 || r.pending != nil {
			return runtimecfg.ErrVersionConflict
		}
	} else {
		if candidate.Version < cur.Version || topologiesEqual(*cur, candidate) {
			return nil
		}
		if candidate.Version > 0 && candidate.Version == cur.Version {
			return runtimecfg.ErrVersionConflict
		}
		if ch := r.pending; ch != nil {
			if !topologiesEqual(ch.candidate, candidate) {
				return runtimecfg.ErrVersionConflict
			}
			r.publishLocked(ch)
			return nil
		}
	}
	ch := &topologyChange{candidate: candidate}
	for _, id := range slices.Sorted(maps.Keys(r.preparers)) {
		prepared, err := r.preparers[id](ctx, candidate.Clone())
		if err != nil {
			ch.release()
			return err
		}
		ch.prepared = append(ch.prepared, prepared)
	}
	if err := ctx.Err(); err != nil {
		ch.release()
		return err
	}
	if persist == nil {
		r.publishLocked(ch)
		return nil
	}
	r.pending = ch
	r.applyMu.Unlock()
	committed := false
	defer func() {
		r.applyMu.Lock()
		if r.pending != ch {
			return
		}
		if committed {
			r.publishLocked(ch)
			return
		}
		r.pending = nil
		ch.release()
	}()
	var err error
	committed, err = persist()
	return err
}

func (r *DynamicRouter) publishLocked(ch *topologyChange) {
	r.pending = nil
	candidate := ch.candidate
	for _, prepared := range ch.prepared {
		if prepared.Commit != nil {
			prepared.Commit()
		}
	}
	r.current.Store(&candidate)
	ch.release()
	r.subMu.Lock()
	ids := slices.Sorted(maps.Keys(r.subscribers))
	callbacks := make([]func(storageport.Topology), 0, len(ids))
	for _, id := range ids {
		callbacks = append(callbacks, r.subscribers[id])
	}
	r.subMu.Unlock()

	for _, fn := range callbacks {
		fn(candidate.Clone())
	}
}

func endpointsEqual(a, b storageport.Endpoint) bool {
	return a.ID == b.ID &&
		a.Driver == b.Driver &&
		a.Kind == b.Kind &&
		a.Locality == b.Locality &&
		a.URI == b.URI &&
		a.Path == b.Path &&
		a.Database == b.Database &&
		a.Username == b.Username &&
		a.Password == b.Password &&
		a.TLSCA == b.TLSCA &&
		a.TLSCert == b.TLSCert &&
		a.TLSKey == b.TLSKey &&
		a.MaxPoolSize == b.MaxPoolSize &&
		a.Timeout == b.Timeout &&
		maps.Equal(a.Options, b.Options)
}

func bindingsEqual(a, b storageport.Bindings) bool {
	return a.Config == b.Config &&
		a.Audit == b.Audit &&
		a.Jobs == b.Jobs &&
		a.Blob == b.Blob &&
		a.Cache == b.Cache &&
		a.RateLimit == b.RateLimit &&
		a.PubSub == b.PubSub &&
		a.Search == b.Search &&
		a.Default == b.Default &&
		maps.Equal(a.Groups, b.Groups) &&
		maps.Equal(a.Extensions, b.Extensions) &&
		maps.Equal(a.DomainBlobs, b.DomainBlobs) &&
		maps.Equal(a.DomainSearch, b.DomainSearch)
}

func poolsEqual(a, b map[string]storageport.StoragePool) bool {
	if len(a) != len(b) {
		return false
	}
	for id, pa := range a {
		pb, ok := b[id]
		if !ok || pa.ID != pb.ID || pa.Kind != pb.Kind || pa.Primary != pb.Primary ||
			pa.ColdStoreID != pb.ColdStoreID || pa.FallbackReadStoreID != pb.FallbackReadStoreID ||
			!slices.Equal(pa.ReadReplicas, pb.ReadReplicas) || !slices.Equal(pa.Standbys, pb.Standbys) {
			return false
		}
	}
	return true
}

func topologiesEqual(a, b storageport.Topology) bool {
	if a.Version != b.Version || a.ClusterMode != b.ClusterMode || len(a.Stores) != len(b.Stores) {
		return false
	}
	if !bindingsEqual(a.Bindings, b.Bindings) || !poolsEqual(a.Pools, b.Pools) {
		return false
	}
	if !slices.Equal(normalizeCordonedStores(a.CordonedStores, a.Stores), normalizeCordonedStores(b.CordonedStores, b.Stores)) {
		return false
	}
	for id, epA := range a.Stores {
		epB, ok := b.Stores[id]
		if !ok || !endpointsEqual(epA, epB) {
			return false
		}
	}
	return true
}
