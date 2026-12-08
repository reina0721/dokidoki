package topology

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

// RouterMutator exposes controlled atomic topology mutation to system.storage.sync
// and system.storage.manager without letting arbitrary consumers replace the topology.
type RouterMutator interface {
	Apply(next storageport.Topology) error
	BootstrapConfigStoreID() string
}

// DynamicRouter is a thread-safe, lock-free-read implementation of storage.Router
// and RouterMutator backed by atomic.Pointer[storage.Topology].
type DynamicRouter struct {
	bootstrapClusterMode storageport.ClusterMode
	bootstrapConfigID    string
	bootstrapConfigEP    storageport.Endpoint
	hasBootstrapConfig   bool

	current atomic.Pointer[storageport.Topology]

	applyMu sync.Mutex

	subMu       sync.Mutex
	nextSubID   uint64
	subscribers map[uint64]func(storageport.Topology)
}

var (
	_ storageport.Router = (*DynamicRouter)(nil)
	_ RouterMutator      = (*DynamicRouter)(nil)
)

// NewDynamicRouter constructs a DynamicRouter pinned to initial's Tier-0 bootstrap
// cluster mode and ConfigStore endpoint.
func NewDynamicRouter(initial storageport.Topology) *DynamicRouter {
	cp := initial.Clone()
	if cp.ClusterMode == "" {
		cp.ClusterMode = storageport.ClusterSingleNode
	}
	if cp.Stores == nil {
		cp.Stores = map[string]storageport.Endpoint{}
	}
	r := &DynamicRouter{
		bootstrapClusterMode: cp.ClusterMode,
		bootstrapConfigID:    cp.Bindings.Config,
		subscribers:          map[uint64]func(storageport.Topology){},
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

// BootstrapConfigStoreID returns the immutable Tier-0 bootstrap ConfigStore ID.
func (r *DynamicRouter) BootstrapConfigStoreID() string {
	if r == nil {
		return ""
	}
	return r.bootstrapConfigID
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

// Apply validates next, enforces Tier-0 ClusterMode and Bindings.Config immutability,
// atomically publishes the new topology snapshot, and notifies subscribers in deterministic order.
func (r *DynamicRouter) Apply(next storageport.Topology) error {
	if r == nil {
		return storageport.ErrInvalidStorageState
	}
	r.applyMu.Lock()
	defer r.applyMu.Unlock()

	candidate := next.Clone()
	if candidate.ClusterMode == "" {
		candidate.ClusterMode = r.bootstrapClusterMode
	}
	if r.bootstrapClusterMode != "" && candidate.ClusterMode != r.bootstrapClusterMode {
		return fmt.Errorf("%w: clusterMode %q cannot replace bootstrap mode %q",
			storageport.ErrBootstrapStoreLock, candidate.ClusterMode, r.bootstrapClusterMode)
	}
	if r.hasBootstrapConfig {
		if candidate.Bindings.Config != r.bootstrapConfigID {
			return fmt.Errorf("%w: config binding %q cannot replace tier-0 store %q",
				storageport.ErrBootstrapStoreLock, candidate.Bindings.Config, r.bootstrapConfigID)
		}
		ep, ok := candidate.Stores[r.bootstrapConfigID]
		if !ok {
			return fmt.Errorf("%w: tier-0 config store %q cannot be removed",
				storageport.ErrBootstrapStoreLock, r.bootstrapConfigID)
		}
		if !endpointsEqual(ep, r.bootstrapConfigEP) {
			return fmt.Errorf("%w: tier-0 config store %q endpoint cannot be modified",
				storageport.ErrBootstrapStoreLock, r.bootstrapConfigID)
		}
	}

	if err := candidate.Validate(); err != nil {
		return err
	}

	cur := r.current.Load()
	if cur != nil && topologiesEqual(*cur, candidate) {
		return nil
	}

	r.current.Store(&candidate)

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
	return nil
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
		a.PubSub == b.PubSub &&
		a.Search == b.Search &&
		a.Default == b.Default &&
		maps.Equal(a.Groups, b.Groups) &&
		maps.Equal(a.Extensions, b.Extensions) &&
		maps.Equal(a.DomainBlobs, b.DomainBlobs) &&
		maps.Equal(a.DomainSearch, b.DomainSearch)
}

func topologiesEqual(a, b storageport.Topology) bool {
	if a.Version != b.Version || a.ClusterMode != b.ClusterMode || len(a.Stores) != len(b.Stores) {
		return false
	}
	if !bindingsEqual(a.Bindings, b.Bindings) {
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
