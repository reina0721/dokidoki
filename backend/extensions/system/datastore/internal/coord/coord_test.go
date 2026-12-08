package coord

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// --- Live in-memory storage.Router for testing ---

type liveRouter struct {
	mu   sync.RWMutex
	top  storageport.Topology
	subs map[int]func(storageport.Topology)
	next int
}

func newLiveRouter(initial storageport.Topology) *liveRouter {
	return &liveRouter{
		top:  initial.Clone(),
		subs: map[int]func(storageport.Topology){},
	}
}

func (r *liveRouter) ClusterMode() storageport.ClusterMode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.top.ClusterMode == "" {
		return storageport.ClusterSingleNode
	}
	return r.top.ClusterMode
}

func (r *liveRouter) Snapshot() storageport.Topology {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.top.Clone()
}

func (r *liveRouter) Subscribe(fn func(storageport.Topology)) func() {
	r.mu.Lock()
	id := r.next
	r.next++
	r.subs[id] = fn
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.subs, id)
		r.mu.Unlock()
	}
}

func (r *liveRouter) SubscriberCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.subs)
}

func (r *liveRouter) Update(next storageport.Topology) {
	r.mu.Lock()
	r.top = next.Clone()
	callbacks := make([]func(storageport.Topology), 0, len(r.subs))
	for _, fn := range r.subs {
		callbacks = append(callbacks, fn)
	}
	r.mu.Unlock()

	snap := next.Clone()
	for _, fn := range callbacks {
		fn(snap)
	}
}

func (r *liveRouter) ResolveRole(role string) (storageport.Endpoint, bool) {
	return r.Snapshot().ResolveRole(role)
}

func (r *liveRouter) ResolveExtension(manifestID, group string, supported ...storageport.EngineKind) (storageport.Endpoint, error) {
	return r.Snapshot().ResolveExtension(manifestID, group, supported...)
}

func (r *liveRouter) StoresByKind(kind storageport.EngineKind) []storageport.Endpoint {
	return r.Snapshot().StoresByKind(kind)
}

func (r *liveRouter) RedactedView() storageport.TopologyView {
	return r.Snapshot().RedactedView()
}

// --- In-memory datastore.Backend & DriverPlugin test harness ---

type memState struct {
	mu          sync.RWMutex
	collections map[string]map[string]datastoreport.Document
	specs       map[string]datastoreport.CollectionSpec
	sequences   map[string]int64
}

func newMemState() *memState {
	return &memState{
		collections: map[string]map[string]datastoreport.Document{},
		specs:       map[string]datastoreport.CollectionSpec{},
		sequences:   map[string]int64{},
	}
}

type memTx struct {
	owner string
	// Staged documents written inside this transaction (col -> id -> doc, nil means deleted).
	staged map[string]map[string]datastoreport.Document
	mu     sync.Mutex
}

type memBackend struct {
	driver  string
	ep      storageport.Endpoint
	state   *memState
	harness *memDriverHarness

	closed   atomic.Bool
	closeCh  chan struct{}
	closeSeq sync.Once
	opCount  atomic.Int64
}

type memDriverHarness struct {
	mu      sync.Mutex
	states  map[string]*memState
	opened  map[string][]*memBackend
	pingErr map[string]error

	onPing   func(ep storageport.Endpoint) error
	onEnsure func(ep storageport.Endpoint, spec datastoreport.CollectionSpec) error
	onUpsert func(ep storageport.Endpoint, col string, batch []datastoreport.RawDoc) ([]datastoreport.RawDoc, error)
	onScan   func(ep storageport.Endpoint, col string) error
}

func newMemDriverHarness() *memDriverHarness {
	return &memDriverHarness{
		states:  map[string]*memState{},
		opened:  map[string][]*memBackend{},
		pingErr: map[string]error{},
	}
}

func (h *memDriverHarness) stateFor(ep storageport.Endpoint) *memState {
	key := ep.ID
	if ep.Path != "" {
		key = ep.ID + "|" + ep.Path
	} else if ep.URI != "" {
		key = ep.ID + "|" + ep.URI + "|" + ep.Database
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st, ok := h.states[key]
	if !ok {
		st = newMemState()
		h.states[key] = st
	}
	return st
}

func (h *memDriverHarness) plugin(id string, drivers ...string) datastoreport.DriverPlugin {
	return datastoreport.DriverPlugin{
		ID:      id,
		Drivers: drivers,
		Open: func(_ context.Context, ep storageport.Endpoint) (datastoreport.Backend, error) {
			b := &memBackend{
				driver:  ep.Driver,
				ep:      ep.Clone(),
				state:   h.stateFor(ep),
				harness: h,
				closeCh: make(chan struct{}),
			}
			h.mu.Lock()
			h.opened[ep.ID] = append(h.opened[ep.ID], b)
			h.mu.Unlock()
			return b, nil
		},
	}
}

func (h *memDriverHarness) backends(storeID string) []*memBackend {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.opened[storeID])
}

func (h *memDriverHarness) setPingError(storeID string, err error) {
	h.mu.Lock()
	h.pingErr[storeID] = err
	h.mu.Unlock()
}

func (b *memBackend) DriverName() string { return b.driver }
func (b *memBackend) EndpointID() string { return b.ep.ID }

func (b *memBackend) checkOpen() error {
	if b.closed.Load() {
		return fmt.Errorf("%w: backend %q is closed", datastoreport.ErrUnavailable, b.ep.ID)
	}
	return nil
}

func (b *memBackend) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	b.harness.mu.Lock()
	err := b.harness.pingErr[b.ep.ID]
	hook := b.harness.onPing
	b.harness.mu.Unlock()
	if err != nil {
		return err
	}
	if hook != nil {
		return hook(b.ep)
	}
	return nil
}

func (b *memBackend) Close(_ context.Context) error {
	b.closed.Store(true)
	b.closeSeq.Do(func() { close(b.closeCh) })
	return nil
}

func (b *memBackend) EnsureCollection(ctx context.Context, spec datastoreport.CollectionSpec) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	b.harness.mu.Lock()
	hook := b.harness.onEnsure
	b.harness.mu.Unlock()
	if hook != nil {
		if err := hook(b.ep, spec); err != nil {
			return err
		}
	}
	b.state.mu.Lock()
	defer b.state.mu.Unlock()
	if _, ok := b.state.collections[spec.Name]; !ok {
		b.state.collections[spec.Name] = map[string]datastoreport.Document{}
	}
	b.state.specs[spec.Name] = spec
	return nil
}

func (b *memBackend) WithinTx(ctx context.Context, owner string, fn func(txCtx context.Context) error) error {
	if err := b.checkOpen(); err != nil {
		return err
	}
	if _, has, err := transaction.HandleFrom(ctx, owner); err != nil {
		return err
	} else if has {
		return fn(ctx)
	}

	tx := &memTx{
		owner:  owner,
		staged: map[string]map[string]datastoreport.Document{},
	}
	txCtx := transaction.WithHandle(ctx, owner, tx)
	if err := fn(txCtx); err != nil {
		return err
	}

	// Commit staged writes atomically into backing state.
	b.state.mu.Lock()
	defer b.state.mu.Unlock()
	tx.mu.Lock()
	defer tx.mu.Unlock()
	for col, docs := range tx.staged {
		if _, ok := b.state.collections[col]; !ok {
			b.state.collections[col] = map[string]datastoreport.Document{}
		}
		for id, doc := range docs {
			if doc == nil {
				delete(b.state.collections[col], id)
			} else {
				b.state.collections[col][id] = datastoreport.CloneDoc(doc)
			}
		}
	}
	return nil
}

func (b *memBackend) txFrom(ctx context.Context, owner string) (*memTx, error) {
	h, ok, err := transaction.HandleFrom(ctx, owner)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	tx, ok := h.(*memTx)
	if !ok {
		return nil, transaction.ErrCrossOwnerTransaction
	}
	return tx, nil
}

func (b *memBackend) NextSequence(ctx context.Context, owner, key string, step int64) (int64, error) {
	if err := b.checkOpen(); err != nil {
		return 0, err
	}
	if _, err := b.txFrom(ctx, owner); err != nil {
		return 0, err
	}
	b.state.mu.Lock()
	defer b.state.mu.Unlock()
	fullKey := owner + ":" + key
	b.state.sequences[fullKey] += step
	return b.state.sequences[fullKey], nil
}

func (b *memBackend) EnsureSequenceAtLeast(ctx context.Context, owner, key string, floor int64) (int64, error) {
	if err := b.checkOpen(); err != nil {
		return 0, err
	}
	if _, err := b.txFrom(ctx, owner); err != nil {
		return 0, err
	}
	b.state.mu.Lock()
	defer b.state.mu.Unlock()
	fullKey := owner + ":" + key
	if b.state.sequences[fullKey] < floor {
		b.state.sequences[fullKey] = floor
	}
	return b.state.sequences[fullKey], nil
}

func (b *memBackend) Inspect(ctx context.Context, name string) (datastoreport.CollectionStats, error) {
	if err := ctx.Err(); err != nil {
		return datastoreport.CollectionStats{}, err
	}
	if err := b.checkOpen(); err != nil {
		return datastoreport.CollectionStats{}, err
	}
	b.state.mu.RLock()
	defer b.state.mu.RUnlock()
	return datastoreport.CollectionStats{
		Name:  name,
		Count: int64(len(b.state.collections[name])),
	}, nil
}

func (b *memBackend) ListCollections(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := b.checkOpen(); err != nil {
		return nil, err
	}
	b.state.mu.RLock()
	defer b.state.mu.RUnlock()
	return slices.Sorted(maps.Keys(b.state.collections)), nil
}

func (b *memBackend) ScanCollection(ctx context.Context, name string, batchSize int, fn func(batch []datastoreport.RawDoc) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	b.harness.mu.Lock()
	hook := b.harness.onScan
	b.harness.mu.Unlock()
	if hook != nil {
		if err := hook(b.ep, name); err != nil {
			return err
		}
	}
	if batchSize <= 0 {
		batchSize = 64
	}
	b.state.mu.RLock()
	col := b.state.collections[name]
	ids := slices.Sorted(maps.Keys(col))
	all := make([]datastoreport.RawDoc, 0, len(ids))
	for _, id := range ids {
		all = append(all, datastoreport.RawDoc{
			ID:  id,
			Doc: datastoreport.CloneDoc(col[id]),
		})
	}
	b.state.mu.RUnlock()

	for i := 0; i < len(all); i += batchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(i+batchSize, len(all))
		if err := fn(all[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (b *memBackend) UpsertRawBatch(ctx context.Context, name string, batch []datastoreport.RawDoc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	b.harness.mu.Lock()
	hook := b.harness.onUpsert
	b.harness.mu.Unlock()
	if hook != nil {
		var err error
		batch, err = hook(b.ep, name, batch)
		if err != nil {
			return err
		}
	}
	b.state.mu.Lock()
	defer b.state.mu.Unlock()
	if _, ok := b.state.collections[name]; !ok {
		b.state.collections[name] = map[string]datastoreport.Document{}
	}
	for _, item := range batch {
		cp := datastoreport.CloneDoc(item.Doc)
		if cp == nil {
			cp = datastoreport.Document{}
		}
		id := item.ID
		if id == "" {
			id = datastoreport.EnsureDocID(cp, "_id")
		} else {
			cp["_id"] = id
		}
		b.state.collections[name][id] = cp
	}
	return nil
}

func (b *memBackend) Collection(owner, name string) datastoreport.Collection {
	return &memCollection{backend: b, owner: owner, name: name}
}

type memCollection struct {
	backend *memBackend
	owner   string
	name    string
}

func (c *memCollection) Name() string { return c.name }

func (c *memCollection) mergedDocs(tx *memTx) map[string]datastoreport.Document {
	c.backend.state.mu.RLock()
	base := c.backend.state.collections[c.name]
	merged := make(map[string]datastoreport.Document, len(base))
	for id, doc := range base {
		merged[id] = datastoreport.CloneDoc(doc)
	}
	c.backend.state.mu.RUnlock()

	if tx != nil {
		tx.mu.Lock()
		for id, doc := range tx.staged[c.name] {
			if doc == nil {
				delete(merged, id)
			} else {
				merged[id] = datastoreport.CloneDoc(doc)
			}
		}
		tx.mu.Unlock()
	}
	return merged
}

func (c *memCollection) InsertOne(ctx context.Context, raw any) error {
	if err := c.backend.checkOpen(); err != nil {
		return err
	}
	c.backend.opCount.Add(1)
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return err
	}
	doc, err := datastoreport.EncodeDoc(raw)
	if err != nil {
		return err
	}
	id := datastoreport.EnsureDocID(doc, "_id")

	if tx != nil {
		existing := c.mergedDocs(tx)
		if _, dup := existing[id]; dup {
			return datastoreport.ErrDuplicateKey
		}
		tx.mu.Lock()
		if tx.staged[c.name] == nil {
			tx.staged[c.name] = map[string]datastoreport.Document{}
		}
		tx.staged[c.name][id] = doc
		tx.mu.Unlock()
		return nil
	}

	c.backend.state.mu.Lock()
	defer c.backend.state.mu.Unlock()
	if c.backend.state.collections[c.name] == nil {
		c.backend.state.collections[c.name] = map[string]datastoreport.Document{}
	}
	if _, dup := c.backend.state.collections[c.name][id]; dup {
		return datastoreport.ErrDuplicateKey
	}
	c.backend.state.collections[c.name][id] = doc
	return nil
}

func (c *memCollection) InsertMany(ctx context.Context, docs []any, ordered bool) error {
	var firstErr error
	for _, d := range docs {
		if err := c.InsertOne(ctx, d); err != nil {
			if ordered {
				return err
			}
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (c *memCollection) matchingDocs(ctx context.Context, filter datastoreport.Filter) ([]datastoreport.Document, error) {
	if err := c.backend.checkOpen(); err != nil {
		return nil, err
	}
	c.backend.opCount.Add(1)
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return nil, err
	}
	merged := c.mergedDocs(tx)
	ids := slices.Sorted(maps.Keys(merged))
	out := make([]datastoreport.Document, 0, len(ids))
	for _, id := range ids {
		ok, err := datastoreport.MatchFilter(merged[id], filter)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, merged[id])
		}
	}
	return out, nil
}

func (c *memCollection) FindOne(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOneOptions, out any) error {
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		return datastoreport.ErrNotFound
	}
	datastoreport.SortDocs(docs, opts.Sort)
	return datastoreport.DecodeDoc(datastoreport.ProjectDoc(docs[0], opts.Projection), out)
}

func (c *memCollection) Find(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOptions, outSlicePtr any) error {
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return err
	}
	datastoreport.SortDocs(docs, opts.Sort)
	if opts.Skip > 0 {
		if int(opts.Skip) >= len(docs) {
			docs = nil
		} else {
			docs = docs[opts.Skip:]
		}
	}
	if opts.Limit > 0 && int(opts.Limit) < len(docs) {
		docs = docs[:opts.Limit]
	}
	projected := make([]datastoreport.Document, len(docs))
	for i, d := range docs {
		projected[i] = datastoreport.ProjectDoc(d, opts.Projection)
	}
	return datastoreport.DecodeSlice(projected, outSlicePtr)
}

func (c *memCollection) Count(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return 0, err
	}
	return int64(len(docs)), nil
}

func (c *memCollection) UpdateOne(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, upsert bool) (datastoreport.UpdateResult, error) {
	if err := c.backend.checkOpen(); err != nil {
		return datastoreport.UpdateResult{}, err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	if len(docs) == 0 {
		if !upsert {
			return datastoreport.UpdateResult{}, nil
		}
		doc := datastoreport.Document{}
		datastoreport.SeedUpsertFilter(doc, filter)
		if _, err := datastoreport.ApplyMutation(doc, mutation, true); err != nil {
			return datastoreport.UpdateResult{}, err
		}
		id := datastoreport.EnsureDocID(doc, "_id")
		c.writeDoc(tx, id, doc)
		return datastoreport.UpdateResult{Upserted: 1}, nil
	}
	target := datastoreport.CloneDoc(docs[0])
	changed, err := datastoreport.ApplyMutation(target, mutation, false)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	id := datastoreport.EnsureDocID(target, "_id")
	c.writeDoc(tx, id, target)
	var mod int64
	if changed {
		mod = 1
	}
	return datastoreport.UpdateResult{Matched: 1, Modified: mod}, nil
}

func (c *memCollection) UpdateMany(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation) (datastoreport.UpdateResult, error) {
	if err := c.backend.checkOpen(); err != nil {
		return datastoreport.UpdateResult{}, err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	var res datastoreport.UpdateResult
	for _, d := range docs {
		target := datastoreport.CloneDoc(d)
		changed, err := datastoreport.ApplyMutation(target, mutation, false)
		if err != nil {
			return datastoreport.UpdateResult{}, err
		}
		id := datastoreport.EnsureDocID(target, "_id")
		c.writeDoc(tx, id, target)
		res.Matched++
		if changed {
			res.Modified++
		}
	}
	return res, nil
}

func (c *memCollection) ReplaceOne(ctx context.Context, filter datastoreport.Filter, raw any, upsert bool) (datastoreport.UpdateResult, error) {
	if err := c.backend.checkOpen(); err != nil {
		return datastoreport.UpdateResult{}, err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	doc, err := datastoreport.EncodeDoc(raw)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	if len(docs) == 0 {
		if !upsert {
			return datastoreport.UpdateResult{}, nil
		}
		id := datastoreport.EnsureDocID(doc, "_id")
		c.writeDoc(tx, id, doc)
		return datastoreport.UpdateResult{Upserted: 1}, nil
	}
	id := datastoreport.EnsureDocID(docs[0], "_id")
	doc["_id"] = id
	c.writeDoc(tx, id, doc)
	return datastoreport.UpdateResult{Matched: 1, Modified: 1}, nil
}

func (c *memCollection) FindOneAndUpdate(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, opts datastoreport.FindOneAndUpdateOptions, out any) error {
	if err := c.backend.checkOpen(); err != nil {
		return err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		if !opts.Upsert {
			return datastoreport.ErrNotFound
		}
		doc := datastoreport.Document{}
		datastoreport.SeedUpsertFilter(doc, filter)
		if _, err := datastoreport.ApplyMutation(doc, mutation, true); err != nil {
			return err
		}
		id := datastoreport.EnsureDocID(doc, "_id")
		c.writeDoc(tx, id, doc)
		if opts.ReturnAfter {
			return datastoreport.DecodeDoc(datastoreport.ProjectDoc(doc, opts.Projection), out)
		}
		return nil
	}
	datastoreport.SortDocs(docs, opts.Sort)
	before := datastoreport.CloneDoc(docs[0])
	after := datastoreport.CloneDoc(docs[0])
	if _, err := datastoreport.ApplyMutation(after, mutation, false); err != nil {
		return err
	}
	id := datastoreport.EnsureDocID(after, "_id")
	c.writeDoc(tx, id, after)
	if opts.ReturnAfter {
		return datastoreport.DecodeDoc(datastoreport.ProjectDoc(after, opts.Projection), out)
	}
	return datastoreport.DecodeDoc(datastoreport.ProjectDoc(before, opts.Projection), out)
}

func (c *memCollection) FindOneAndReplace(ctx context.Context, filter datastoreport.Filter, raw any, opts datastoreport.FindOneAndUpdateOptions, out any) error {
	if err := c.backend.checkOpen(); err != nil {
		return err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return err
	}
	doc, err := datastoreport.EncodeDoc(raw)
	if err != nil {
		return err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		if !opts.Upsert {
			return datastoreport.ErrNotFound
		}
		id := datastoreport.EnsureDocID(doc, "_id")
		c.writeDoc(tx, id, doc)
		if opts.ReturnAfter {
			return datastoreport.DecodeDoc(datastoreport.ProjectDoc(doc, opts.Projection), out)
		}
		return nil
	}
	datastoreport.SortDocs(docs, opts.Sort)
	before := datastoreport.CloneDoc(docs[0])
	id := datastoreport.EnsureDocID(before, "_id")
	doc["_id"] = id
	c.writeDoc(tx, id, doc)
	if opts.ReturnAfter {
		return datastoreport.DecodeDoc(datastoreport.ProjectDoc(doc, opts.Projection), out)
	}
	return datastoreport.DecodeDoc(datastoreport.ProjectDoc(before, opts.Projection), out)
}

func (c *memCollection) FindOneAndDelete(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOneOptions, out any) error {
	if err := c.backend.checkOpen(); err != nil {
		return err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		return datastoreport.ErrNotFound
	}
	datastoreport.SortDocs(docs, opts.Sort)
	id := datastoreport.EnsureDocID(docs[0], "_id")
	c.writeDoc(tx, id, nil)
	return datastoreport.DecodeDoc(datastoreport.ProjectDoc(docs[0], opts.Projection), out)
}

func (c *memCollection) DeleteOne(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	if err := c.backend.checkOpen(); err != nil {
		return 0, err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return 0, err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return 0, err
	}
	if len(docs) == 0 {
		return 0, nil
	}
	id := datastoreport.EnsureDocID(docs[0], "_id")
	c.writeDoc(tx, id, nil)
	return 1, nil
}

func (c *memCollection) DeleteMany(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	if err := c.backend.checkOpen(); err != nil {
		return 0, err
	}
	tx, err := c.backend.txFrom(ctx, c.owner)
	if err != nil {
		return 0, err
	}
	docs, err := c.matchingDocs(ctx, filter)
	if err != nil {
		return 0, err
	}
	for _, d := range docs {
		id := datastoreport.EnsureDocID(d, "_id")
		c.writeDoc(tx, id, nil)
	}
	return int64(len(docs)), nil
}

func (c *memCollection) BulkWrite(ctx context.Context, ops []datastoreport.BulkOp, ordered bool) (datastoreport.BulkResult, error) {
	var res datastoreport.BulkResult
	var firstErr error
	for _, op := range ops {
		var err error
		switch op.Kind {
		case datastoreport.BulkInsert:
			err = c.InsertOne(ctx, op.Doc)
			if err == nil {
				res.Inserted++
			}
		case datastoreport.BulkUpdateOne:
			var r datastoreport.UpdateResult
			r, err = c.UpdateOne(ctx, op.Filter, op.Mutation, op.Upsert)
			res.Matched += r.Matched
			res.Modified += r.Modified
			res.Upserted += r.Upserted
		case datastoreport.BulkUpdateMany:
			var r datastoreport.UpdateResult
			r, err = c.UpdateMany(ctx, op.Filter, op.Mutation)
			res.Matched += r.Matched
			res.Modified += r.Modified
		case datastoreport.BulkReplaceOne:
			var r datastoreport.UpdateResult
			r, err = c.ReplaceOne(ctx, op.Filter, op.Doc, op.Upsert)
			res.Matched += r.Matched
			res.Modified += r.Modified
			res.Upserted += r.Upserted
		case datastoreport.BulkDeleteOne:
			var n int64
			n, err = c.DeleteOne(ctx, op.Filter)
			res.Deleted += n
		case datastoreport.BulkDeleteMany:
			var n int64
			n, err = c.DeleteMany(ctx, op.Filter)
			res.Deleted += n
		}
		if err != nil {
			if ordered {
				return res, err
			}
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return res, firstErr
}

func (c *memCollection) AggregateGroup(ctx context.Context, req datastoreport.GroupQuery, outSlicePtr any) error {
	docs, err := c.matchingDocs(ctx, datastoreport.All())
	if err != nil {
		return err
	}
	rows, err := datastoreport.EvaluateGroupQuery(docs, req)
	if err != nil {
		return err
	}
	return datastoreport.DecodeSlice(rows, outSlicePtr)
}

func (c *memCollection) writeDoc(tx *memTx, id string, doc datastoreport.Document) {
	if tx != nil {
		tx.mu.Lock()
		if tx.staged[c.name] == nil {
			tx.staged[c.name] = map[string]datastoreport.Document{}
		}
		if doc == nil {
			tx.staged[c.name][id] = nil
		} else {
			tx.staged[c.name][id] = datastoreport.CloneDoc(doc)
		}
		tx.mu.Unlock()
		return
	}
	c.backend.state.mu.Lock()
	defer c.backend.state.mu.Unlock()
	if c.backend.state.collections[c.name] == nil {
		c.backend.state.collections[c.name] = map[string]datastoreport.Document{}
	}
	if doc == nil {
		delete(c.backend.state.collections[c.name], id)
	} else {
		c.backend.state.collections[c.name][id] = datastoreport.CloneDoc(doc)
	}
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func newBaseTopology() storageport.Topology {
	return storageport.Topology{
		Version:     1,
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"store_v1": {
				ID:       "store_v1",
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     "/mem/v1.db",
			},
			"store_v2": {
				ID:       "store_v2",
				Driver:   "postgresql",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityNetworkShared,
				URI:      "postgres://localhost:5432/v2",
				Database: "v2",
			},
			"store_doc": {
				ID:       "store_doc",
				Driver:   "mongodb",
				Kind:     storageport.KindDocument,
				Locality: storageport.LocalityNetworkShared,
				URI:      "mongodb://localhost:27017",
				Database: "dokidoki_doc",
			},
			"store_bad": {
				ID:       "store_bad",
				Driver:   "postgresql",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityNetworkShared,
				URI:      "postgres://unreachable:5432/bad",
				Database: "bad",
			},
		},
		Bindings: storageport.Bindings{
			Config:     "store_v1",
			Default:    "store_v1",
			Groups:     map[string]string{},
			Extensions: map[string]string{},
		},
	}
}

func setupTestCoordinator(t *testing.T, top storageport.Topology, schemas *SchemaCollection) (*Coordinator, *liveRouter, *memDriverHarness, *host.App) {
	t.Helper()
	harness := newMemDriverHarness()
	drivers := NewDriverCollection()
	for _, spec := range []struct {
		id     string
		driver string
	}{
		{"driver.sqlite", "sqlite"},
		{"driver.postgres", "postgresql"},
		{"driver.mongo", "mongodb"},
	} {
		if err := drivers.AddDriver(harness.plugin(spec.id, spec.driver)); err != nil {
			t.Fatalf("AddDriver(%s): %v", spec.id, err)
		}
	}
	router := newLiveRouter(top)
	clk := &testClock{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	c := New(Options{
		Topology:     router,
		Clock:        clk,
		Drivers:      drivers,
		Schemas:      schemas,
		DrainTimeout: 5 * time.Second,
		WarmupBudget: 2 * time.Second,
	})
	app, err := host.New(host.Plan{
		Units: []host.Unit{{
			ID:      "system.datastore.coordinator",
			Init:    c.Init,
			Quiesce: c.Quiesce,
		}},
	}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	return c, router, harness, app
}

func TestEpochPoolDeduplicationAndCrossOwnerIsolation(t *testing.T) {
	schemas := NewSchemaCollection()
	scopeA := spi.ConsumerScope{UnitID: "domains.accounts.svc", ManifestID: "domains.accounts", Group: "identity"}
	scopeB := spi.ConsumerScope{UnitID: "domains.profiles.svc", ManifestID: "domains.profiles", Group: "identity"}
	if err := schemas.AddScopedSchema(scopeA, datastoreport.SchemaSpec{
		ID:          "accounts.v1",
		Collections: []datastoreport.CollectionSpec{{Name: "accounts"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := schemas.AddScopedSchema(scopeB, datastoreport.SchemaSpec{
		ID:          "profiles.v1",
		Collections: []datastoreport.CollectionSpec{{Name: "profiles"}},
	}); err != nil {
		t.Fatal(err)
	}

	c, _, harness, app := setupTestCoordinator(t, newBaseTopology(), schemas)
	storeA, err := c.BindStore(scopeA)
	if err != nil {
		t.Fatal(err)
	}
	storeB, err := c.BindStore(scopeB)
	if err != nil {
		t.Fatal(err)
	}

	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	// Physical backend must be deduplicated by Endpoint.ID!
	if got := len(harness.backends("store_v1")); got != 1 {
		t.Fatalf("expected 1 deduplicated backend for store_v1, got %d", got)
	}

	ctx := t.Context()
	if err := storeB.Collection("profiles").InsertOne(ctx, datastoreport.Document{"_id": "p1", "bio": "hello"}); err != nil {
		t.Fatalf("seed profile: %v", err)
	}

	err = storeA.WithinTx(ctx, func(txCtx context.Context) error {
		if err := storeA.Collection("accounts").InsertOne(txCtx, datastoreport.Document{"_id": "a1", "name": "alice"}); err != nil {
			return fmt.Errorf("owner insert inside tx failed: %w", err)
		}

		// Re-entrant WithinTx by same owner must succeed.
		if err := storeA.WithinTx(txCtx, func(innerCtx context.Context) error {
			return storeA.Collection("accounts").InsertOne(innerCtx, datastoreport.Document{"_id": "a2", "name": "bob"})
		}); err != nil {
			return fmt.Errorf("re-entrant WithinTx failed: %w", err)
		}

		// Foreign owner read/write/sequence/tx using storeA's txCtx MUST fail with ErrCrossOwnerTransaction!
		var out datastoreport.Document
		if err := storeB.Collection("profiles").FindOne(txCtx, datastoreport.Eq("_id", "p1"), datastoreport.FindOneOptions{}, &out); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("foreign FindOne expected ErrCrossOwnerTransaction, got %v", err)
		}
		if err := storeB.Collection("profiles").InsertOne(txCtx, datastoreport.Document{"_id": "p2"}); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("foreign InsertOne expected ErrCrossOwnerTransaction, got %v", err)
		}
		if _, err := storeB.NextSequence(txCtx, "seq", 1); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("foreign NextSequence expected ErrCrossOwnerTransaction, got %v", err)
		}
		if err := storeB.WithinTx(txCtx, func(context.Context) error { return nil }); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("foreign WithinTx expected ErrCrossOwnerTransaction, got %v", err)
		}

		// Explicitly detaching tx allows cross-owner work outside storeA's transaction.
		detached := storeA.DetachTx(txCtx)
		if err := storeB.Collection("profiles").InsertOne(detached, datastoreport.Document{"_id": "p2", "bio": "detached"}); err != nil {
			return fmt.Errorf("detached foreign insert failed: %w", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithinTx: %v", err)
	}

	cntA, err := storeA.Collection("accounts").Count(ctx, datastoreport.All())
	if err != nil || cntA != 2 {
		t.Fatalf("accounts count = %d, err = %v, want 2", cntA, err)
	}
	cntB, err := storeB.Collection("profiles").Count(ctx, datastoreport.All())
	if err != nil || cntB != 2 {
		t.Fatalf("profiles count = %d, err = %v, want 2", cntB, err)
	}
}

func TestEpochPoolConcurrentOpsAndTxPinningDuringHotSwap(t *testing.T) {
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{UnitID: "domains.orders.svc", ManifestID: "domains.orders", Group: "commerce"}
	if err := schemas.AddScopedSchema(scope, datastoreport.SchemaSpec{
		ID:          "orders.v1",
		Collections: []datastoreport.CollectionSpec{{Name: "orders"}},
	}); err != nil {
		t.Fatal(err)
	}

	c, router, harness, app := setupTestCoordinator(t, newBaseTopology(), schemas)
	store, err := c.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	gen1Backend := harness.backends("store_v1")[0]

	// Seed an initial document on Gen 1.
	ctx := t.Context()
	if err := store.Collection("orders").InsertOne(ctx, datastoreport.Document{"_id": "seed", "gen": int64(1)}); err != nil {
		t.Fatal(err)
	}

	// Start an in-flight transaction on Gen 1 and hold it open across the hot-swap.
	txEntered := make(chan struct{})
	releaseTx := make(chan struct{})
	txDone := make(chan error, 1)
	go func() {
		txDone <- store.WithinTx(ctx, func(txCtx context.Context) error {
			if err := store.Collection("orders").InsertOne(txCtx, datastoreport.Document{"_id": "tx_before_swap", "gen": int64(1)}); err != nil {
				return err
			}
			close(txEntered)
			<-releaseTx
			// Even AFTER hot-swap to store_v2 (Gen 2), ops on txCtx MUST execute on Gen 1!
			if err := store.Collection("orders").InsertOne(txCtx, datastoreport.Document{"_id": "tx_after_swap", "gen": int64(1)}); err != nil {
				return err
			}
			var found datastoreport.Document
			if err := store.Collection("orders").FindOne(txCtx, datastoreport.Eq("_id", "tx_before_swap"), datastoreport.FindOneOptions{}, &found); err != nil {
				return fmt.Errorf("tx read on gen1 failed: %w", err)
			}
			return nil
		})
	}()
	<-txEntered

	// Run concurrent readers and writers continuously across the hot-swap to verify zero dropped ops.
	stopWorkers := make(chan struct{})
	preSwapStarted := make(chan struct{}, 6)
	postSwapStarted := make(chan struct{}, 6)
	var swapped atomic.Bool
	var workerWG sync.WaitGroup
	var workerErrs atomic.Int64
	var workerOps atomic.Int64
	for w := range 6 {
		workerWG.Add(1)
		go func(workerID int) {
			defer workerWG.Done()
			sentPre := false
			sentPost := false
			for i := 0; ; i++ {
				select {
				case <-stopWorkers:
					return
				default:
				}
				docID := fmt.Sprintf("w%d-%d", workerID, i)
				if err := store.Collection("orders").InsertOne(ctx, datastoreport.Document{"_id": docID, "w": int64(workerID)}); err != nil {
					workerErrs.Add(1)
					return
				}
				if _, err := store.Collection("orders").Count(ctx, datastoreport.Eq("_id", docID)); err != nil {
					workerErrs.Add(1)
					return
				}
				workerOps.Add(1)
				if !sentPre {
					sentPre = true
					preSwapStarted <- struct{}{}
				} else if swapped.Load() && !sentPost {
					sentPost = true
					postSwapStarted <- struct{}{}
				}
			}
		}(w)
	}
	for range 6 {
		<-preSwapStarted
	}

	// Trigger live Topology hot-swap: domains.orders -> store_v2 (postgresql).
	nextTop := router.Snapshot()
	nextTop.Version = 2
	nextTop.Bindings.Extensions["domains.orders"] = "store_v2"
	router.Update(nextTop)
	swapped.Store(true)
	for range 6 {
		<-postSwapStarted
	}

	// New ops must immediately route to store_v2 (Gen 2) while Gen 1 stays open for the in-flight tx.
	if gotID, gotDrv := store.StoreID(), store.ActiveDriver(); gotID != "store_v2" || gotDrv != "postgresql" {
		t.Fatalf("after swap: storeID=%q driver=%q, want store_v2/postgresql", gotID, gotDrv)
	}
	if gen1Backend.closed.Load() {
		t.Fatal("Gen 1 backend closed prematurely while in-flight transaction was still active!")
	}
	statuses := c.SlotStatuses()
	if len(statuses) != 1 || statuses[0].ActiveGeneration != 2 || statuses[0].DrainingGenerations != 1 || statuses[0].LastSwapError != "" {
		t.Fatalf("unexpected SlotStatuses during drain: %+v", statuses)
	}

	// Insert a marker doc outside tx; it must land on Gen 2 (store_v2).
	if err := store.Collection("orders").InsertOne(ctx, datastoreport.Document{"_id": "post_swap_gen2", "gen": int64(2)}); err != nil {
		t.Fatalf("insert on Gen 2 failed: %v", err)
	}

	// Release the in-flight Gen 1 transaction and stop concurrent workers.
	close(releaseTx)
	if err := <-txDone; err != nil {
		t.Fatalf("in-flight Gen 1 tx failed: %v", err)
	}
	close(stopWorkers)
	workerWG.Wait()

	if errs := workerErrs.Load(); errs != 0 {
		t.Fatalf("observed %d dropped/failed concurrent operations during hot-swap", errs)
	}
	if workerOps.Load() == 0 {
		t.Fatal("expected concurrent workers to complete operations")
	}

	// Wait deterministically for Gen 1 backend Close after refs hit 0.
	select {
	case <-gen1Backend.closeCh:
	case <-time.After(3 * time.Second):
		t.Fatal("Gen 1 backend did not close after refs reached 0")
	}

	// Verify tx_after_swap committed to Gen 1 state, while post_swap_gen2 landed on Gen 2 state!
	gen1Docs := gen1Backend.state.collections["orders"]
	if _, ok := gen1Docs["tx_after_swap"]; !ok {
		t.Fatal("expected tx_after_swap to commit on Gen 1 backend")
	}
	if _, leaked := gen1Docs["post_swap_gen2"]; leaked {
		t.Fatal("post_swap_gen2 unexpectedly landed on Gen 1 instead of Gen 2")
	}

	gen2Backend := harness.backends("store_v2")[0]
	gen2Docs := gen2Backend.state.collections["orders"]
	if _, ok := gen2Docs["post_swap_gen2"]; !ok {
		t.Fatal("expected post_swap_gen2 on Gen 2 backend")
	}
	if _, leaked := gen2Docs["tx_after_swap"]; leaked {
		t.Fatal("tx_after_swap unexpectedly leaked onto Gen 2 backend")
	}

	// Drain worker cleans up slot draining counter right after closeBackend.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := c.SlotStatuses()
		if len(st) == 1 && st[0].DrainingGenerations == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("expected DrainingGenerations to reach 0, got %+v", c.SlotStatuses())
}

func TestEpochPoolFailedWarmupAbortsSwapAndRecordsError(t *testing.T) {
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{UnitID: "domains.billing.svc", ManifestID: "domains.billing", Group: "commerce"}
	if err := schemas.AddScopedSchema(scope, datastoreport.SchemaSpec{
		ID:          "billing.v1",
		Collections: []datastoreport.CollectionSpec{{Name: "invoices"}},
	}); err != nil {
		t.Fatal(err)
	}

	c, router, harness, app := setupTestCoordinator(t, newBaseTopology(), schemas)
	harness.setPingError("store_bad", errors.New("connection refused"))

	store, err := c.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	ctx := t.Context()
	if err := store.Collection("invoices").InsertOne(ctx, datastoreport.Document{"_id": "inv1"}); err != nil {
		t.Fatal(err)
	}

	// Attempt swap to unreachable store_bad.
	badTop := router.Snapshot()
	badTop.Version = 2
	badTop.Bindings.Extensions["domains.billing"] = "store_bad"
	router.Update(badTop)

	// Gen 1 must remain active and serving cleanly!
	if store.StoreID() != "store_v1" {
		t.Fatalf("store swapped despite Ping failure: got %q, want store_v1", store.StoreID())
	}
	if cnt, err := store.Collection("invoices").Count(ctx, datastoreport.All()); err != nil || cnt != 1 {
		t.Fatalf("Gen 1 count after failed swap = %d, err = %v, want 1", cnt, err)
	}

	// Failed candidate backend must have been closed cleanly.
	badBackends := harness.backends("store_bad")
	if len(badBackends) != 1 || !badBackends[0].closed.Load() {
		t.Fatalf("expected failed warmup backend for store_bad to be closed, got %d backends", len(badBackends))
	}

	statuses := c.SlotStatuses()
	if len(statuses) != 1 {
		t.Fatalf("unexpected statuses: %+v", statuses)
	}
	if statuses[0].ActiveGeneration != 1 || statuses[0].StoreID != "store_v1" {
		t.Fatalf("expected active Gen 1 on store_v1, got %+v", statuses[0])
	}
	if !strings.Contains(statuses[0].LastSwapError, "connection refused") || statuses[0].LastSwapAt == 0 {
		t.Fatalf("expected LastSwapError and LastSwapAt to be recorded, got %+v", statuses[0])
	}

	// Subsequent healthy swap clears LastSwapError.
	goodTop := router.Snapshot()
	goodTop.Version = 3
	goodTop.Bindings.Extensions["domains.billing"] = "store_v2"
	router.Update(goodTop)

	if store.StoreID() != "store_v2" {
		t.Fatalf("expected healthy swap to store_v2, got %q", store.StoreID())
	}
	statuses = c.SlotStatuses()
	if statuses[0].LastSwapError != "" || statuses[0].StoreID != "store_v2" {
		t.Fatalf("expected LastSwapError cleared after healthy swap, got %+v", statuses[0])
	}
}

func TestEpochPoolPartialSwapOnSharedStoreKeepsOldGenAlive(t *testing.T) {
	schemas := NewSchemaCollection()
	scopeA := spi.ConsumerScope{ManifestID: "domains.alpha", Group: "core"}
	scopeB := spi.ConsumerScope{ManifestID: "domains.beta", Group: "core"}

	c, router, harness, app := setupTestCoordinator(t, newBaseTopology(), schemas)
	storeA, _ := c.BindStore(scopeA)
	storeB, _ := c.BindStore(scopeB)
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	gen1 := harness.backends("store_v1")[0]

	// Swap ONLY alpha to store_v2; beta still references store_v1 (Gen 1).
	top2 := router.Snapshot()
	top2.Version = 2
	top2.Bindings.Extensions["domains.alpha"] = "store_v2"
	router.Update(top2)

	if storeA.StoreID() != "store_v2" || storeB.StoreID() != "store_v1" {
		t.Fatalf("unexpected routing: alpha=%q beta=%q", storeA.StoreID(), storeB.StoreID())
	}
	if gen1.closed.Load() {
		t.Fatal("Gen 1 closed while domains.beta still references store_v1")
	}
	if err := storeB.Collection("notes").InsertOne(t.Context(), datastoreport.Document{"_id": "n1"}); err != nil {
		t.Fatalf("beta write on Gen 1 failed: %v", err)
	}

	// Now move beta to store_v2 as well: reuses Gen 2 and drains Gen 1.
	top3 := router.Snapshot()
	top3.Version = 3
	top3.Bindings.Extensions["domains.beta"] = "store_v2"
	router.Update(top3)

	if len(harness.backends("store_v2")) != 1 {
		t.Fatalf("expected beta to reuse existing store_v2 generation, opened %d backends", len(harness.backends("store_v2")))
	}
	select {
	case <-gen1.closeCh:
	case <-time.After(3 * time.Second):
		t.Fatal("Gen 1 did not close after last referencing scope swapped away")
	}
}

func TestDataMigratorFullLiveMigrationWriteFreezeAndChecksum(t *testing.T) {
	schemas := NewSchemaCollection()
	scopeCatalog := spi.ConsumerScope{ManifestID: "domains.catalog", Group: "media"}
	scopeEmpty := spi.ConsumerScope{ManifestID: "domains.empty", Group: "media"}
	if err := schemas.AddScopedSchema(scopeCatalog, datastoreport.SchemaSpec{
		ID: "catalog.v1",
		Collections: []datastoreport.CollectionSpec{
			{Name: "catalog_items"},
			{Name: "catalog_tags"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := schemas.AddScopedSchema(scopeEmpty, datastoreport.SchemaSpec{
		ID:          "empty.v1",
		Collections: []datastoreport.CollectionSpec{{Name: "empty_items"}},
	}); err != nil {
		t.Fatal(err)
	}

	c, router, _, app := setupTestCoordinator(t, newBaseTopology(), schemas)
	catalogStore, _ := c.BindStore(scopeCatalog)
	_, _ = c.BindStore(scopeEmpty)
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	ctx := t.Context()
	for i := range 10 {
		if err := catalogStore.Collection("catalog_items").InsertOne(ctx, datastoreport.Document{
			"_id":   fmt.Sprintf("item-%02d", i),
			"title": fmt.Sprintf("Title %d", i),
			"score": int64(i * 100),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := catalogStore.Collection("catalog_tags").InsertOne(ctx, datastoreport.Document{
		"_id":  "tag-1",
		"name": "anime",
	}); err != nil {
		t.Fatal(err)
	}

	migrator := c.Migrator()
	hasCatalog, err := migrator.HasPersistedData(ctx, "extension", "domains.catalog")
	if err != nil || !hasCatalog {
		t.Fatalf("HasPersistedData(domains.catalog) = %v, %v; want true, nil", hasCatalog, err)
	}
	hasEmpty, err := migrator.HasPersistedData(ctx, "extension", "domains.empty")
	if err != nil || hasEmpty {
		t.Fatalf("HasPersistedData(domains.empty) = %v, %v; want false, nil", hasEmpty, err)
	}

	var sawFreezeReject atomic.Bool
	var sawLiveReadDuringFreeze atomic.Bool
	onCutover := func(cutCtx context.Context) error {
		// While cutover runs, writes MUST be frozen and reads MUST stay live!
		if err := catalogStore.Collection("catalog_items").InsertOne(cutCtx, datastoreport.Document{"_id": "blocked"}); errors.Is(err, datastoreport.ErrWriteFrozen) {
			sawFreezeReject.Store(true)
		} else {
			return fmt.Errorf("expected ErrWriteFrozen during cutover, got %v", err)
		}
		if cnt, err := catalogStore.Collection("catalog_items").Count(cutCtx, datastoreport.All()); err == nil && cnt == 10 {
			sawLiveReadDuringFreeze.Store(true)
		} else {
			return fmt.Errorf("expected live read during freeze to see 10 items, got cnt=%d err=%v", cnt, err)
		}

		// Persist updated binding and trigger live EpochPool hot-swap to store_doc (mongodb)!
		nextTop := router.Snapshot()
		nextTop.Version++
		nextTop.Bindings.Extensions["domains.catalog"] = "store_doc"
		router.Update(nextTop)
		return nil
	}

	st, err := migrator.ExecuteMigration(ctx, storageport.MigrationRequest{
		ScopeKind:     "extension",
		Target:        "domains.catalog",
		TargetStoreID: "store_doc",
	}, "store_v1", "admin-1", onCutover)
	if err != nil {
		t.Fatalf("ExecuteMigration: %v (status=%+v)", err, st)
	}
	if st.State != "completed" || st.VerifiedChecksum == "" || st.CopiedDocuments != 11 || st.CompletedCollections != 2 || st.TotalCollections != 2 {
		t.Fatalf("unexpected migration status: %+v", st)
	}
	if !sawFreezeReject.Load() || !sawLiveReadDuringFreeze.Load() {
		t.Fatalf("expected freeze write reject (%v) and live read (%v)", sawFreezeReject.Load(), sawLiveReadDuringFreeze.Load())
	}
	if catalogStore.StoreID() != "store_doc" || catalogStore.ActiveDriver() != "mongodb" {
		t.Fatalf("expected catalogStore cut over to store_doc/mongodb, got %s/%s", catalogStore.StoreID(), catalogStore.ActiveDriver())
	}

	// Writes must be unfrozen cleanly and land on store_doc.
	if err := catalogStore.Collection("catalog_items").InsertOne(ctx, datastoreport.Document{"_id": "item-post", "title": "After Cutover"}); err != nil {
		t.Fatalf("post-migration write failed: %v", err)
	}
	cnt, err := catalogStore.Collection("catalog_items").Count(ctx, datastoreport.All())
	if err != nil || cnt != 11 {
		t.Fatalf("target store item count = %d, err = %v, want 11", cnt, err)
	}

	// Verify migration history retrieval.
	got, ok, err := migrator.GetMigration(ctx, st.ID)
	if err != nil || !ok || got.VerifiedChecksum != st.VerifiedChecksum {
		t.Fatalf("GetMigration(%s) = %+v, %v, %v", st.ID, got, ok, err)
	}
	listed, err := migrator.ListMigrations(ctx, 10)
	if err != nil || len(listed) != 1 || listed[0].ID != st.ID {
		t.Fatalf("ListMigrations = %+v, err=%v", listed, err)
	}
}

func TestDataMigratorChecksumMismatchAbortsAndUnfreezes(t *testing.T) {
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{ManifestID: "domains.ledger", Group: "finance"}
	if err := schemas.AddScopedSchema(scope, datastoreport.SchemaSpec{
		ID:          "ledger.v1",
		Collections: []datastoreport.CollectionSpec{{Name: "entries"}},
	}); err != nil {
		t.Fatal(err)
	}

	c, _, harness, app := setupTestCoordinator(t, newBaseTopology(), schemas)
	// Corrupt document payload on target store_v2 so SHA-256 verification catches it!
	harness.mu.Lock()
	harness.onUpsert = func(ep storageport.Endpoint, _ string, batch []datastoreport.RawDoc) ([]datastoreport.RawDoc, error) {
		if ep.ID != "store_v2" {
			return batch, nil
		}
		corrupted := make([]datastoreport.RawDoc, len(batch))
		for i, item := range batch {
			cp := datastoreport.CloneDoc(item.Doc)
			cp["amount"] = int64(-999999)
			corrupted[i] = datastoreport.RawDoc{ID: item.ID, Doc: cp, ExpiresAt: item.ExpiresAt}
		}
		return corrupted, nil
	}
	harness.mu.Unlock()

	store, _ := c.BindStore(scope)
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	ctx := t.Context()
	if err := store.Collection("entries").InsertOne(ctx, datastoreport.Document{"_id": "e1", "amount": int64(500)}); err != nil {
		t.Fatal(err)
	}

	cutoverCalled := false
	st, err := c.Migrator().ExecuteMigration(ctx, storageport.MigrationRequest{
		ScopeKind:     "extension",
		Target:        "domains.ledger",
		TargetStoreID: "store_v2",
	}, "store_v1", "admin", func(context.Context) error {
		cutoverCalled = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("expected checksum mismatch error, got err=%v status=%+v", err, st)
	}
	if cutoverCalled {
		t.Fatal("onCutover must NOT be called when SHA-256 verification fails")
	}
	if st.State != "failed" || st.Error == "" {
		t.Fatalf("expected failed status, got %+v", st)
	}
	// Writes must have been cleanly unfrozen after abort!
	if err := store.Collection("entries").InsertOne(ctx, datastoreport.Document{"_id": "e2", "amount": int64(200)}); err != nil {
		t.Fatalf("writes remained frozen after checksum mismatch abort: %v", err)
	}
}

func TestDataMigratorConflictRejectionAndCopyOnly(t *testing.T) {
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{ManifestID: "domains.posts", Group: "community"}
	if err := schemas.AddScopedSchema(scope, datastoreport.SchemaSpec{
		ID:          "posts.v1",
		Collections: []datastoreport.CollectionSpec{{Name: "posts"}},
	}); err != nil {
		t.Fatal(err)
	}

	c, _, harness, app := setupTestCoordinator(t, newBaseTopology(), schemas)
	store, _ := c.BindStore(scope)
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	ctx := t.Context()
	if err := store.Collection("posts").InsertOne(ctx, datastoreport.Document{"_id": "post-1", "body": "hi"}); err != nil {
		t.Fatal(err)
	}

	// Pause first migration during source ScanCollection.
	inCopy := make(chan struct{})
	releaseCopy := make(chan struct{})
	var once sync.Once
	harness.mu.Lock()
	harness.onScan = func(ep storageport.Endpoint, col string) error {
		if ep.ID == "store_v1" && col == "posts" {
			once.Do(func() {
				close(inCopy)
				<-releaseCopy
			})
		}
		return nil
	}
	harness.mu.Unlock()

	firstDone := make(chan error, 1)
	cutoverCalled := false
	go func() {
		_, err := c.Migrator().ExecuteMigration(ctx, storageport.MigrationRequest{
			ScopeKind:     "extension",
			Target:        "domains.posts",
			TargetStoreID: "store_v2",
			CopyOnly:      true,
		}, "store_v1", "admin", func(context.Context) error {
			cutoverCalled = true
			return nil
		})
		firstDone <- err
	}()
	<-inCopy

	// Second concurrent migration for the same (scopeKind, target) MUST fail with ErrMigrationConflict!
	_, conflictErr := c.Migrator().ExecuteMigration(ctx, storageport.MigrationRequest{
		ScopeKind:     "extension",
		Target:        "domains.posts",
		TargetStoreID: "store_doc",
	}, "store_v1", "admin", nil)
	if !errors.Is(conflictErr, storageport.ErrMigrationConflict) {
		t.Fatalf("expected ErrMigrationConflict, got %v", conflictErr)
	}

	close(releaseCopy)
	if err := <-firstDone; err != nil {
		t.Fatalf("CopyOnly migration failed: %v", err)
	}
	if cutoverCalled {
		t.Fatal("CopyOnly migration must not invoke onCutover")
	}
	if store.StoreID() != "store_v1" {
		t.Fatalf("CopyOnly migration unexpectedly switched store to %q", store.StoreID())
	}
}

func TestScopeRoutingRolesAndSystemScopes(t *testing.T) {
	top := newBaseTopology()
	top.Bindings.Jobs = "store_v2"
	top.Bindings.Audit = "store_doc"
	top.Bindings.Default = "store_v1"
	top.Bindings.Groups["analytics"] = "store_doc"
	top.Bindings.Extensions["domains.override"] = "store_v2"

	c, _, _, app := setupTestCoordinator(t, top, NewSchemaCollection())
	jobsStore, _ := c.BindStore(spi.ConsumerScope{ManifestID: "system.jobs"})
	auditStore, _ := c.BindStore(spi.ConsumerScope{ManifestID: "system.auditstore"})
	eventStore, _ := c.BindStore(spi.ConsumerScope{ManifestID: "system.eventbus"})
	groupStore, _ := c.BindStore(spi.ConsumerScope{ManifestID: "domains.metrics", Group: "analytics"})
	overrideStore, _ := c.BindStore(spi.ConsumerScope{ManifestID: "domains.override", Group: "analytics"})
	defaultStore, _ := c.BindStore(spi.ConsumerScope{ManifestID: "domains.other", Group: "misc"})

	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	cases := []struct {
		name  string
		store datastoreport.Store
		want  string
	}{
		{"system.jobs", jobsStore, "store_v2"},
		{"system.auditstore", auditStore, "store_doc"},
		{"system.eventbus", eventStore, "store_v2"},
		{"group binding", groupStore, "store_doc"},
		{"extension override", overrideStore, "store_v2"},
		{"default fallback", defaultStore, "store_v1"},
	}
	for _, tc := range cases {
		if got := tc.store.StoreID(); got != tc.want {
			t.Errorf("%s resolved to %q, want %q", tc.name, got, tc.want)
		}
	}
	if err := c.Probe(t.Context()); err != nil {
		t.Fatalf("Probe: %v", err)
	}
}
