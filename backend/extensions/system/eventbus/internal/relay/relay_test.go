package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// fakeClock provides deterministic UTC timestamps for backoff and lease tests.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(start time.Time) *fakeClock {
	return &fakeClock{now: start.UTC()}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// memBroker is an in-process pub/sub broker implementing realtime.Broker for wakeup tests.
type memBroker struct {
	mu        sync.Mutex
	nextID    uint64
	subs      map[string]map[uint64]func(context.Context, []byte)
	published []string
}

var _ realtime.Broker = (*memBroker)(nil)

func newMemBroker() *memBroker {
	return &memBroker{
		subs: map[string]map[uint64]func(context.Context, []byte){},
	}
}

func (b *memBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	b.mu.Lock()
	b.published = append(b.published, channel+":"+string(payload))
	handlers := make([]func(context.Context, []byte), 0, len(b.subs[channel]))
	for _, h := range b.subs[channel] {
		handlers = append(handlers, h)
	}
	b.mu.Unlock()

	cp := slices.Clone(payload)
	for _, h := range handlers {
		h(ctx, cp)
	}
	return nil
}

func (b *memBroker) Subscribe(_ context.Context, channel string, handler func(context.Context, []byte)) (func(), error) {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	if b.subs[channel] == nil {
		b.subs[channel] = map[uint64]func(context.Context, []byte){}
	}
	b.subs[channel][id] = handler
	b.mu.Unlock()

	return func() {
		b.mu.Lock()
		delete(b.subs[channel], id)
		b.mu.Unlock()
	}, nil
}

func (b *memBroker) subscriberCount(channel string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs[channel])
}

// memPhysicalStore simulates one physical database backend with atomic local
// transactions, unique primary keys, declarative unique indexes, and canonical
// contracts/infra/datastore filter/mutation evaluation.
type memPhysicalStore struct {
	id string

	mu           sync.Mutex
	cols         map[string]map[string]datastoreport.Document
	specs        map[string]datastoreport.CollectionSpec
	ensureCounts map[string]int
}

func newMemPhysicalStore(id string) *memPhysicalStore {
	return &memPhysicalStore{
		id:           id,
		cols:         map[string]map[string]datastoreport.Document{},
		specs:        map[string]datastoreport.CollectionSpec{},
		ensureCounts: map[string]int{},
	}
}

func (p *memPhysicalStore) ensureCount(collection string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ensureCounts[collection]
}

func (p *memPhysicalStore) cloneColsLocked() map[string]map[string]datastoreport.Document {
	out := make(map[string]map[string]datastoreport.Document, len(p.cols))
	for cname, docs := range p.cols {
		c := make(map[string]datastoreport.Document, len(docs))
		for id, doc := range docs {
			c[id] = datastoreport.CloneDoc(doc)
		}
		out[cname] = c
	}
	return out
}

type memTx struct {
	backend *memPhysicalStore
	mu      sync.Mutex
	cols    map[string]map[string]datastoreport.Document
}

// memScopedStore wraps a physical backend with a single extension owner scope.
type memScopedStore struct {
	owner   string
	backend *memPhysicalStore
}

var (
	_ datastoreport.Store = (*memScopedStore)(nil)
)

func (s *memScopedStore) Owner() string        { return s.owner }
func (s *memScopedStore) StoreID() string      { return s.backend.id }
func (s *memScopedStore) ActiveDriver() string { return "memory" }

func (s *memScopedStore) Collection(name string) datastoreport.Collection {
	return &memCollection{store: s, name: name}
}

func (s *memScopedStore) EnsureCollection(_ context.Context, spec datastoreport.CollectionSpec) error {
	s.backend.mu.Lock()
	defer s.backend.mu.Unlock()
	s.backend.ensureCounts[spec.Name]++
	s.backend.specs[spec.Name] = spec
	if _, ok := s.backend.cols[spec.Name]; !ok {
		s.backend.cols[spec.Name] = map[string]datastoreport.Document{}
	}
	return nil
}

func (s *memScopedStore) DetachTx(ctx context.Context) context.Context {
	return transaction.DetachOwner(ctx)
}

func (s *memScopedStore) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	handle, hasHandle, err := transaction.HandleFrom(ctx, s.owner)
	if err != nil {
		return err
	}
	if hasHandle {
		tx, ok := handle.(*memTx)
		if !ok || tx.backend != s.backend {
			return transaction.ErrCrossOwnerTransaction
		}
		return fn(ctx)
	}

	s.backend.mu.Lock()
	staged := s.backend.cloneColsLocked()
	s.backend.mu.Unlock()

	tx := &memTx{
		backend: s.backend,
		cols:    staged,
	}
	txCtx := transaction.WithHandle(ctx, s.owner, tx)
	if err := fn(txCtx); err != nil {
		// Atomic rollback: staged writes are discarded cleanly.
		return err
	}

	tx.mu.Lock()
	committed := tx.cols
	tx.mu.Unlock()

	s.backend.mu.Lock()
	s.backend.cols = committed
	s.backend.mu.Unlock()
	return nil
}

func (s *memScopedStore) NextSequence(context.Context, string, int64) (int64, error) {
	return 1, nil
}

func (s *memScopedStore) EnsureSequenceAtLeast(_ context.Context, _ string, floor int64) (int64, error) {
	return floor, nil
}

func (s *memScopedStore) Inspect(_ context.Context, collection string) (datastoreport.CollectionStats, error) {
	s.backend.mu.Lock()
	defer s.backend.mu.Unlock()
	return datastoreport.CollectionStats{
		Name:  collection,
		Count: int64(len(s.backend.cols[collection])),
	}, nil
}

func (s *memScopedStore) ListCollections(context.Context) ([]string, error) {
	s.backend.mu.Lock()
	defer s.backend.mu.Unlock()
	return slices.Sorted(maps.Keys(s.backend.cols)), nil
}

func (s *memScopedStore) ScanCollection(context.Context, string, int, func([]datastoreport.RawDoc) error) error {
	return nil
}

func (s *memScopedStore) UpsertRawBatch(context.Context, string, []datastoreport.RawDoc) error {
	return nil
}

func (s *memScopedStore) Ping(context.Context) error { return nil }

func (s *memScopedStore) withCols(ctx context.Context, fn func(cols map[string]map[string]datastoreport.Document, specs map[string]datastoreport.CollectionSpec) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	handle, hasHandle, err := transaction.HandleFrom(ctx, s.owner)
	if err != nil {
		return err
	}
	if hasHandle {
		tx, ok := handle.(*memTx)
		if !ok || tx.backend != s.backend {
			return transaction.ErrCrossOwnerTransaction
		}
		tx.mu.Lock()
		defer tx.mu.Unlock()
		s.backend.mu.Lock()
		specsCopy := maps.Clone(s.backend.specs)
		s.backend.mu.Unlock()
		return fn(tx.cols, specsCopy)
	}
	s.backend.mu.Lock()
	defer s.backend.mu.Unlock()
	return fn(s.backend.cols, s.backend.specs)
}

type memCollection struct {
	store *memScopedStore
	name  string
}

var _ datastoreport.Collection = (*memCollection)(nil)

func (c *memCollection) Name() string { return c.name }

func checkUniqueViolation(docs map[string]datastoreport.Document, spec datastoreport.CollectionSpec, candidateID string, candidate datastoreport.Document) error {
	for _, idx := range spec.Indexes {
		if !idx.Unique || len(idx.Keys) == 0 {
			continue
		}
		for existingID, existingDoc := range docs {
			if existingID == candidateID {
				continue
			}
			allEqual := true
			for _, k := range idx.Keys {
				cv, cok := datastoreport.ExtractPath(candidate, k.Field)
				ev, eok := datastoreport.ExtractPath(existingDoc, k.Field)
				if !cok || !eok || !datastoreport.EqualValues(cv, ev) {
					allEqual = false
					break
				}
			}
			if allEqual {
				return datastoreport.ErrDuplicateKey
			}
		}
	}
	return nil
}

func (c *memCollection) InsertOne(ctx context.Context, doc any) error {
	encoded, err := datastoreport.EncodeDoc(doc)
	if err != nil {
		return err
	}
	id := datastoreport.EnsureDocID(encoded, "_id")
	return c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, specs map[string]datastoreport.CollectionSpec) error {
		col := cols[c.name]
		if col == nil {
			col = map[string]datastoreport.Document{}
			cols[c.name] = col
		}
		if _, exists := col[id]; exists {
			return datastoreport.ErrDuplicateKey
		}
		if err := checkUniqueViolation(col, specs[c.name], id, encoded); err != nil {
			return err
		}
		col[id] = datastoreport.CloneDoc(encoded)
		return nil
	})
}

func (c *memCollection) InsertMany(ctx context.Context, docs []any, _ bool) error {
	for _, d := range docs {
		if err := c.InsertOne(ctx, d); err != nil {
			return err
		}
	}
	return nil
}

func (c *memCollection) FindOne(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOneOptions, out any) error {
	var found datastoreport.Document
	var matched bool
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, _ map[string]datastoreport.CollectionSpec) error {
		var list []datastoreport.Document
		for _, d := range cols[c.name] {
			ok, err := datastoreport.MatchFilter(d, filter)
			if err != nil {
				return err
			}
			if ok {
				list = append(list, datastoreport.CloneDoc(d))
			}
		}
		if len(list) == 0 {
			return nil
		}
		datastoreport.SortDocs(list, opts.Sort)
		found = list[0]
		matched = true
		return nil
	})
	if err != nil {
		return err
	}
	if !matched {
		return datastoreport.ErrNotFound
	}
	if len(opts.Projection) > 0 {
		found = datastoreport.ProjectDoc(found, opts.Projection)
	}
	return datastoreport.DecodeDoc(found, out)
}

func (c *memCollection) Find(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOptions, outSlicePtr any) error {
	var list []datastoreport.Document
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, _ map[string]datastoreport.CollectionSpec) error {
		for _, d := range cols[c.name] {
			ok, err := datastoreport.MatchFilter(d, filter)
			if err != nil {
				return err
			}
			if ok {
				list = append(list, datastoreport.CloneDoc(d))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	datastoreport.SortDocs(list, opts.Sort)
	if opts.Skip > 0 {
		if int(opts.Skip) >= len(list) {
			list = nil
		} else {
			list = list[opts.Skip:]
		}
	}
	if opts.Limit > 0 && int(opts.Limit) < len(list) {
		list = list[:opts.Limit]
	}
	if len(opts.Projection) > 0 {
		for i, d := range list {
			list[i] = datastoreport.ProjectDoc(d, opts.Projection)
		}
	}
	return datastoreport.DecodeSlice(list, outSlicePtr)
}

func (c *memCollection) Count(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	var n int64
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, _ map[string]datastoreport.CollectionSpec) error {
		for _, d := range cols[c.name] {
			ok, err := datastoreport.MatchFilter(d, filter)
			if err != nil {
				return err
			}
			if ok {
				n++
			}
		}
		return nil
	})
	return n, err
}

func (c *memCollection) UpdateOne(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, upsert bool) (datastoreport.UpdateResult, error) {
	var res datastoreport.UpdateResult
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, specs map[string]datastoreport.CollectionSpec) error {
		col := cols[c.name]
		if col == nil && upsert {
			col = map[string]datastoreport.Document{}
			cols[c.name] = col
		}
		for _, id := range slices.Sorted(maps.Keys(col)) {
			d := col[id]
			ok, err := datastoreport.MatchFilter(d, filter)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			res.Matched = 1
			cp := datastoreport.CloneDoc(d)
			changed, err := datastoreport.ApplyMutation(cp, mutation, false)
			if err != nil {
				return err
			}
			if changed {
				if err := checkUniqueViolation(col, specs[c.name], id, cp); err != nil {
					return err
				}
				col[id] = cp
				res.Modified = 1
			}
			return nil
		}
		if !upsert {
			return nil
		}
		doc := datastoreport.Document{}
		datastoreport.SeedUpsertFilter(doc, filter)
		if _, err := datastoreport.ApplyMutation(doc, mutation, true); err != nil {
			return err
		}
		id := datastoreport.EnsureDocID(doc, "_id")
		if err := checkUniqueViolation(col, specs[c.name], id, doc); err != nil {
			return err
		}
		col[id] = doc
		res.Upserted = 1
		return nil
	})
	return res, err
}

func (c *memCollection) UpdateMany(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation) (datastoreport.UpdateResult, error) {
	var res datastoreport.UpdateResult
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, specs map[string]datastoreport.CollectionSpec) error {
		col := cols[c.name]
		for _, id := range slices.Sorted(maps.Keys(col)) {
			d := col[id]
			ok, err := datastoreport.MatchFilter(d, filter)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			res.Matched++
			cp := datastoreport.CloneDoc(d)
			changed, err := datastoreport.ApplyMutation(cp, mutation, false)
			if err != nil {
				return err
			}
			if changed {
				if err := checkUniqueViolation(col, specs[c.name], id, cp); err != nil {
					return err
				}
				col[id] = cp
				res.Modified++
			}
		}
		return nil
	})
	return res, err
}

func (c *memCollection) ReplaceOne(context.Context, datastoreport.Filter, any, bool) (datastoreport.UpdateResult, error) {
	return datastoreport.UpdateResult{}, datastoreport.ErrNotSupported
}

func (c *memCollection) FindOneAndUpdate(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, opts datastoreport.FindOneAndUpdateOptions, out any) error {
	var resultDoc datastoreport.Document
	found := false
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, specs map[string]datastoreport.CollectionSpec) error {
		col := cols[c.name]
		var matched []datastoreport.Document
		for _, d := range col {
			ok, err := datastoreport.MatchFilter(d, filter)
			if err != nil {
				return err
			}
			if ok {
				matched = append(matched, datastoreport.CloneDoc(d))
			}
		}
		if len(matched) == 0 {
			return nil
		}
		datastoreport.SortDocs(matched, opts.Sort)
		before := matched[0]
		id := fmt.Sprint(before["_id"])
		after := datastoreport.CloneDoc(before)
		if _, err := datastoreport.ApplyMutation(after, mutation, false); err != nil {
			return err
		}
		if err := checkUniqueViolation(col, specs[c.name], id, after); err != nil {
			return err
		}
		col[id] = after
		if opts.ReturnAfter {
			resultDoc = datastoreport.CloneDoc(after)
		} else {
			resultDoc = before
		}
		found = true
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return datastoreport.ErrNotFound
	}
	if len(opts.Projection) > 0 {
		resultDoc = datastoreport.ProjectDoc(resultDoc, opts.Projection)
	}
	return datastoreport.DecodeDoc(resultDoc, out)
}

func (c *memCollection) FindOneAndReplace(context.Context, datastoreport.Filter, any, datastoreport.FindOneAndUpdateOptions, any) error {
	return datastoreport.ErrNotSupported
}

func (c *memCollection) FindOneAndDelete(context.Context, datastoreport.Filter, datastoreport.FindOneOptions, any) error {
	return datastoreport.ErrNotSupported
}

func (c *memCollection) DeleteOne(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	var deleted int64
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, _ map[string]datastoreport.CollectionSpec) error {
		col := cols[c.name]
		for _, id := range slices.Sorted(maps.Keys(col)) {
			ok, err := datastoreport.MatchFilter(col[id], filter)
			if err != nil {
				return err
			}
			if ok {
				delete(col, id)
				deleted = 1
				return nil
			}
		}
		return nil
	})
	return deleted, err
}

func (c *memCollection) DeleteMany(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	var deleted int64
	err := c.store.withCols(ctx, func(cols map[string]map[string]datastoreport.Document, _ map[string]datastoreport.CollectionSpec) error {
		col := cols[c.name]
		for _, id := range slices.Sorted(maps.Keys(col)) {
			ok, err := datastoreport.MatchFilter(col[id], filter)
			if err != nil {
				return err
			}
			if ok {
				delete(col, id)
				deleted++
			}
		}
		return nil
	})
	return deleted, err
}

func (c *memCollection) BulkWrite(context.Context, []datastoreport.BulkOp, bool) (datastoreport.BulkResult, error) {
	return datastoreport.BulkResult{}, datastoreport.ErrNotSupported
}

func (c *memCollection) AggregateGroup(context.Context, datastoreport.GroupQuery, any) error {
	return datastoreport.ErrNotSupported
}

// memRegistry implements StoreRegistry for tests.
type memRegistry struct {
	mu     sync.RWMutex
	stores map[string]datastoreport.Store
}

func newMemRegistry() *memRegistry {
	return &memRegistry{stores: map[string]datastoreport.Store{}}
}

func (r *memRegistry) register(manifestID string, st datastoreport.Store) {
	r.mu.Lock()
	if mem, ok := st.(*memScopedStore); ok {
		for _, spec := range Schema().Collections {
			if mem.backend.ensureCount(spec.Name) == 0 {
				if err := mem.EnsureCollection(context.Background(), spec); err != nil {
					panic(err)
				}
			}
		}
	}
	r.stores[manifestID] = st
	r.mu.Unlock()
}

func (r *memRegistry) ActiveStores() []datastoreport.Store {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := slices.Sorted(maps.Keys(r.stores))
	out := make([]datastoreport.Store, 0, len(keys))
	for _, k := range keys {
		out = append(out, r.stores[k])
	}
	return out
}

func (r *memRegistry) StoreForScope(scope spi.ConsumerScope) (datastoreport.Store, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := scopeOwner(scope)
	st, ok := r.stores[key]
	if !ok {
		return nil, datastoreport.ErrNotFound
	}
	return st, nil
}

func TestTransactionalOutboxCommitAndRollback(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	ordersPhysical := newMemPhysicalStore("orders-db")
	ordersStore := &memScopedStore{owner: "domains.orders", backend: ordersPhysical}

	reg := newMemRegistry()
	reg.register("domains.orders", ordersStore)

	subs := NewSubscriberCollection()
	var received []eventbusport.Event
	var mu sync.Mutex
	if err := subs.AddSubscription(eventbusport.Subscription{
		ID:       "notify.order-created",
		Topic:    "order.created",
		Consumer: "domains.notify",
		Handle: func(_ context.Context, ev eventbusport.Event) error {
			mu.Lock()
			received = append(received, ev)
			mu.Unlock()
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	r := New(Options{
		Registry:    reg,
		Subscribers: subs,
		Clock:       clk,
	})
	pub, err := r.BindPublisher(spi.ConsumerScope{ManifestID: "domains.orders", Group: "commerce"})
	if err != nil {
		t.Fatalf("BindPublisher: %v", err)
	}

	// 1. Failed WithinTx rolls back both domain mutation and outbox record atomically.
	txBoom := errors.New("inventory check failed")
	err = ordersStore.WithinTx(t.Context(), func(txCtx context.Context) error {
		if err := ordersStore.Collection("orders").InsertOne(txCtx, datastoreport.Document{
			"_id":    "ord-rollback",
			"status": "created",
		}); err != nil {
			return err
		}
		payload, err := eventbusport.MarshalPayload(map[string]any{"orderId": "ord-rollback"})
		if err != nil {
			return err
		}
		if err := pub.Publish(txCtx, eventbusport.Event{
			Topic:        "order.created",
			AggregateKey: "ord-rollback",
			Payload:      payload,
			Headers:      map[string]string{"trace": "rollback-1"},
		}); err != nil {
			return err
		}
		return txBoom
	})
	if !errors.Is(err, txBoom) {
		t.Fatalf("WithinTx rollback error = %v, want %v", err, txBoom)
	}

	orderCount, err := ordersStore.Collection("orders").Count(t.Context(), datastoreport.All())
	if err != nil || orderCount != 0 {
		t.Fatalf("expected rolled-back orders count 0, got %d (err=%v)", orderCount, err)
	}
	processed, err := r.SweepOnce(t.Context())
	if err != nil || processed != 0 {
		t.Fatalf("expected 0 processed after rollback, got %d (err=%v)", processed, err)
	}
	stats, err := r.Stats(t.Context())
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.PendingCount != 0 || stats.DeliveredCount != 0 || stats.DeadLetterCount != 0 {
		t.Fatalf("unexpected stats after rollback: %+v", stats)
	}

	// 2. Committed WithinTx persists both business record and outbox event atomically.
	err = ordersStore.WithinTx(t.Context(), func(txCtx context.Context) error {
		if err := ordersStore.Collection("orders").InsertOne(txCtx, datastoreport.Document{
			"_id":    "ord-commit",
			"status": "created",
		}); err != nil {
			return err
		}
		payload, err := eventbusport.MarshalPayload(map[string]any{"orderId": "ord-commit", "amount": int64(4200)})
		if err != nil {
			return err
		}
		return pub.Publish(txCtx, eventbusport.Event{
			Topic:        "order.created",
			AggregateKey: "ord-commit",
			Payload:      payload,
			Headers:      map[string]string{"trace": "commit-1"},
		})
	})
	if err != nil {
		t.Fatalf("WithinTx commit: %v", err)
	}

	stats, err = r.Stats(t.Context())
	if err != nil {
		t.Fatalf("Stats before sweep: %v", err)
	}
	if stats.PendingCount != 1 || stats.DeliveredCount != 0 {
		t.Fatalf("expected 1 pending before sweep, got %+v", stats)
	}

	processed, err = r.SweepOnce(t.Context())
	if err != nil || processed != 1 {
		t.Fatalf("SweepOnce = (%d, %v), want (1, nil)", processed, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("received %d events, want 1", len(received))
	}
	got := received[0]
	if got.ID == "" || got.Topic != "order.created" || got.Producer != "domains.orders" ||
		got.AggregateKey != "ord-commit" || got.OccurredAt != clk.Now().UnixMilli() ||
		got.Headers["trace"] != "commit-1" {
		t.Fatalf("unexpected delivered event: %+v", got)
	}
	var payloadMap map[string]any
	if err := json.Unmarshal(got.Payload, &payloadMap); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payloadMap["orderId"] != "ord-commit" {
		t.Fatalf("unexpected payload: %v", payloadMap)
	}

	stats, err = r.Stats(t.Context())
	if err != nil {
		t.Fatalf("Stats after sweep: %v", err)
	}
	if stats.PendingCount != 0 || stats.DeliveredCount != 1 || stats.DeadLetterCount != 0 {
		t.Fatalf("unexpected stats after sweep: %+v", stats)
	}
	if ordersPhysical.ensureCount(OutboxCollection) != 1 {
		t.Fatalf("expected declarative outbox EnsureCollection count=1, got %d", ordersPhysical.ensureCount(OutboxCollection))
	}
}

func TestConsumerIdempotentDeduplicationAndPartialRetry(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC))
	producerPhysical := newMemPhysicalStore("producer-db")
	billingPhysical := newMemPhysicalStore("billing-db")
	notifyPhysical := newMemPhysicalStore("notify-db")

	producerStore := &memScopedStore{owner: "domains.orders", backend: producerPhysical}
	billingStore := &memScopedStore{owner: "domains.billing", backend: billingPhysical}
	notifyStore := &memScopedStore{owner: "domains.notify", backend: notifyPhysical}

	reg := newMemRegistry()
	reg.register("domains.orders", producerStore)
	reg.register("domains.billing", billingStore)
	reg.register("domains.notify", notifyStore)

	var billingRuns atomic.Int32
	var notifyRuns atomic.Int32
	var sawTxOwner atomic.Bool

	subs := NewSubscriberCollection()
	if err := subs.AddScopedSubscription(
		spi.ConsumerScope{ManifestID: "domains.billing", Group: "commerce"},
		eventbusport.Subscription{
			ID:          "billing.charge",
			Topic:       "order.paid",
			Consumer:    "domains.billing",
			Deduplicate: true,
			Handle: func(ctx context.Context, _ eventbusport.Event) error {
				if transaction.OwnerFrom(ctx) != "domains.billing" {
					sawTxOwner.Store(true)
				}
				billingRuns.Add(1)
				return nil
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := subs.AddScopedSubscription(
		spi.ConsumerScope{ManifestID: "domains.notify", Group: "comms"},
		eventbusport.Subscription{
			ID:          "notify.receipt",
			Topic:       "order.paid",
			Consumer:    "domains.notify",
			Deduplicate: true,
			Handle: func(_ context.Context, _ eventbusport.Event) error {
				if notifyRuns.Add(1) == 1 {
					return errors.New("temporary downstream timeout")
				}
				return nil
			},
		},
	); err != nil {
		t.Fatal(err)
	}

	r := New(Options{
		Registry:    reg,
		Subscribers: subs,
		Clock:       clk,
		BaseBackoff: 1 * time.Second,
	})
	pub, err := r.BindPublisher(spi.ConsumerScope{ManifestID: "domains.orders"})
	if err != nil {
		t.Fatal(err)
	}

	if err := pub.Publish(t.Context(), eventbusport.Event{
		ID:      "evt-dedup-1",
		Topic:   "order.paid",
		Payload: json.RawMessage(`{"orderId":"ord-9"}`),
	}); err != nil {
		t.Fatal(err)
	}

	// Attempt 1: billing succeeds and records _inbox_processed; notify fails and schedules retry.
	if _, err := r.SweepOnce(t.Context()); err != nil {
		t.Fatalf("SweepOnce #1: %v", err)
	}
	if billingRuns.Load() != 1 || notifyRuns.Load() != 1 {
		t.Fatalf("after attempt 1: billing=%d notify=%d, want 1,1", billingRuns.Load(), notifyRuns.Load())
	}
	if sawTxOwner.Load() {
		t.Fatal("handler lacks its consumer transaction")
	}

	// Attempt 2 after backoff: billing is skipped by _inbox_processed, notify succeeds!
	clk.Advance(3 * time.Second)
	if _, err := r.SweepOnce(t.Context()); err != nil {
		t.Fatalf("SweepOnce #2: %v", err)
	}
	if billingRuns.Load() != 1 || notifyRuns.Load() != 2 {
		t.Fatalf("after attempt 2: billing=%d notify=%d, want 1,2", billingRuns.Load(), notifyRuns.Load())
	}

	// Simulate forced replay of the exact same outbox event (e.g. backup restore / manual requeue).
	_, err = producerStore.Collection(OutboxCollection).UpdateOne(
		t.Context(),
		datastoreport.Eq("_id", "evt-dedup-1"),
		datastoreport.NewMutation().
			Set("status", StatusPending).
			Set("nextAttemptAt", clk.Now().UnixMilli()),
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.SweepOnce(t.Context()); err != nil {
		t.Fatalf("SweepOnce replay: %v", err)
	}
	if billingRuns.Load() != 1 || notifyRuns.Load() != 2 {
		t.Fatalf("replay broke idempotency: billing=%d notify=%d, want 1,2", billingRuns.Load(), notifyRuns.Load())
	}

	// Verify declarative index creation on consumer inbox stores.
	if billingPhysical.ensureCount(InboxCollection) != 1 || notifyPhysical.ensureCount(InboxCollection) != 1 {
		t.Fatalf("inbox EnsureCollection counts: billing=%d notify=%d, want 1,1",
			billingPhysical.ensureCount(InboxCollection), notifyPhysical.ensureCount(InboxCollection))
	}
}

func TestRetryBackoffDeadLetterAndStats(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
	phys := newMemPhysicalStore("primary")
	st := &memScopedStore{owner: "domains.billing", backend: phys}

	reg := newMemRegistry()
	reg.register("domains.billing", st)

	var failCalls atomic.Int32
	var panicCalls atomic.Int32

	subs := NewSubscriberCollection()
	if err := subs.AddSubscription(eventbusport.Subscription{
		ID:         "always.fail",
		Topic:      "invoice.failed",
		Consumer:   "domains.accounting",
		MaxRetries: 3,
		Handle: func(context.Context, eventbusport.Event) error {
			failCalls.Add(1)
			return errors.New("ledger rejected write")
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := subs.AddSubscription(eventbusport.Subscription{
		ID:         "always.panic",
		Topic:      "invoice.panic",
		Consumer:   "domains.accounting",
		MaxRetries: 2,
		Handle: func(context.Context, eventbusport.Event) error {
			panicCalls.Add(1)
			panic("unexpected nil deref")
		},
	}); err != nil {
		t.Fatal(err)
	}

	r := New(Options{
		Registry:    reg,
		Subscribers: subs,
		Clock:       clk,
		BaseBackoff: 1 * time.Second,
		MaxBackoff:  5 * time.Second,
	})
	pub, err := r.BindPublisher(spi.ConsumerScope{ManifestID: "domains.billing"})
	if err != nil {
		t.Fatal(err)
	}

	if err := pub.Publish(t.Context(), eventbusport.Event{ID: "evt-fail", Topic: "invoice.failed"}); err != nil {
		t.Fatal(err)
	}

	// Attempt 1 at t=0: fails -> backoff = base * 2^1 = 2s.
	if n, err := r.SweepOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("attempt 1 sweep = (%d, %v), want (1, nil)", n, err)
	}
	var rec outboxRecord
	if err := st.Collection(OutboxCollection).FindOne(t.Context(), datastoreport.Eq("_id", "evt-fail"), datastoreport.FindOneOptions{}, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusPending || rec.Attempts != 1 || rec.NextAttemptAt != clk.Now().UnixMilli()+2000 {
		t.Fatalf("after attempt 1: %+v", rec)
	}

	// Before backoff elapses (t+1s): must not be claimed.
	clk.Advance(1 * time.Second)
	if n, err := r.SweepOnce(t.Context()); err != nil || n != 0 {
		t.Fatalf("premature sweep = (%d, %v), want (0, nil)", n, err)
	}

	// At t+2s: attempt 2 fails -> backoff = base * 2^2 = 4s.
	clk.Advance(1 * time.Second)
	if n, err := r.SweepOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("attempt 2 sweep = (%d, %v), want (1, nil)", n, err)
	}
	if err := st.Collection(OutboxCollection).FindOne(t.Context(), datastoreport.Eq("_id", "evt-fail"), datastoreport.FindOneOptions{}, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusPending || rec.Attempts != 2 || rec.NextAttemptAt != clk.Now().UnixMilli()+4000 {
		t.Fatalf("after attempt 2: %+v", rec)
	}

	stats, err := r.Stats(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if stats.PendingCount != 1 || stats.DeliveredCount != 0 || stats.DeadLetterCount != 0 {
		t.Fatalf("mid-retry stats = %+v, want pending=1", stats)
	}

	// At t+6s: attempt 3 reaches MaxRetries (3) -> dead_letter with lastError preserved.
	clk.Advance(4 * time.Second)
	if n, err := r.SweepOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("attempt 3 sweep = (%d, %v), want (1, nil)", n, err)
	}
	if err := st.Collection(OutboxCollection).FindOne(t.Context(), datastoreport.Eq("_id", "evt-fail"), datastoreport.FindOneOptions{}, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusDeadLetter || rec.Attempts != 3 || rec.LastError == "" {
		t.Fatalf("expected dead_letter with lastError, got %+v", rec)
	}

	// Subsequent sweeps must never reclaim dead_letter.
	clk.Advance(time.Hour)
	if n, err := r.SweepOnce(t.Context()); err != nil || n != 0 {
		t.Fatalf("dead-letter sweep = (%d, %v), want (0, nil)", n, err)
	}
	if failCalls.Load() != 3 {
		t.Fatalf("failCalls = %d, want 3", failCalls.Load())
	}

	// Verify panicking handler is recovered and dead-lettered cleanly too.
	if err := pub.Publish(t.Context(), eventbusport.Event{ID: "evt-panic", Topic: "invoice.panic"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SweepOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	clk.Advance(3 * time.Second)
	if _, err := r.SweepOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if panicCalls.Load() != 2 {
		t.Fatalf("panicCalls = %d, want 2", panicCalls.Load())
	}

	stats, err = r.Stats(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if stats.PendingCount != 0 || stats.DeliveredCount != 0 || stats.DeadLetterCount != 2 {
		t.Fatalf("final stats = %+v, want deadLetter=2", stats)
	}
}

func TestWildcardMatchingAndSharedStoreDeduplication(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC))
	sharedPhysical := newMemPhysicalStore("shared-primary")
	secondaryPhysical := newMemPhysicalStore("secondary")

	ordersStore := &memScopedStore{owner: "domains.orders", backend: sharedPhysical}
	paymentsStore := &memScopedStore{owner: "domains.payments", backend: sharedPhysical}
	auditStore := &memScopedStore{owner: "domains.audit", backend: secondaryPhysical}

	reg := newMemRegistry()
	reg.register("domains.orders", ordersStore)
	reg.register("domains.payments", paymentsStore)
	reg.register("domains.audit", auditStore)

	var exactHits, wildcardHits []string
	subs := NewSubscriberCollection()
	if err := subs.AddSubscription(eventbusport.Subscription{
		ID:       "sub.exact",
		Topic:    "order.paid",
		Consumer: "domains.analytics",
		Handle: func(_ context.Context, ev eventbusport.Event) error {
			exactHits = append(exactHits, ev.Topic)
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := subs.AddSubscription(eventbusport.Subscription{
		ID:       "sub.wildcard",
		Topic:    "order.*",
		Consumer: "domains.analytics",
		Handle: func(_ context.Context, ev eventbusport.Event) error {
			wildcardHits = append(wildcardHits, ev.Topic)
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	r := New(Options{Registry: reg, Subscribers: subs, Clock: clk})
	ordersPub, err := r.BindPublisher(spi.ConsumerScope{ManifestID: "domains.orders"})
	if err != nil {
		t.Fatal(err)
	}
	auditPub, err := r.BindPublisher(spi.ConsumerScope{ManifestID: "domains.audit"})
	if err != nil {
		t.Fatal(err)
	}

	for _, ev := range []eventbusport.Event{
		{ID: "e1", Topic: "order.paid"},
		{ID: "e2", Topic: "order.refunded"},
		{ID: "e3", Topic: "orders.paid"}, // must NOT match "order.*"
	} {
		if err := ordersPub.Publish(t.Context(), ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := auditPub.Publish(t.Context(), eventbusport.Event{ID: "e4", Topic: "order.archived"}); err != nil {
		t.Fatal(err)
	}

	// A copy left on the old shared store after a producer cutover is inert.
	if err := ordersStore.Collection(OutboxCollection).InsertOne(t.Context(), outboxRecord{
		DocID: "stale", ID: "stale", Topic: "order.paid", Producer: "domains.audit", Status: StatusPending,
	}); err != nil {
		t.Fatal(err)
	}
	// Stats must deduplicate shared-primary so pending count is 4 (3 on shared + 1 on secondary), not 7!
	stats, err := r.Stats(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if stats.PendingCount != 4 {
		t.Fatalf("Stats.PendingCount = %d, want 4 (shared physical store must not double-count)", stats.PendingCount)
	}

	processed, err := r.SweepOnce(t.Context())
	if err != nil || processed != 3 {
		t.Fatalf("SweepOnce = (%d, %v), want (3, nil)", processed, err)
	}
	var unmatched outboxRecord
	if err := ordersStore.Collection(OutboxCollection).FindOne(t.Context(), datastoreport.Eq("_id", "e3"), datastoreport.FindOneOptions{}, &unmatched); err != nil {
		t.Fatal(err)
	}
	if unmatched.Status != StatusPending || unmatched.Attempts != 0 {
		t.Fatalf("unmatched topic e3 (orders.paid) must remain untouched pending for sibling binaries, got %+v", unmatched)
	}

	slices.Sort(exactHits)
	slices.Sort(wildcardHits)
	if !slices.Equal(exactHits, []string{"order.paid"}) {
		t.Fatalf("exactHits = %v, want [order.paid]", exactHits)
	}
	if !slices.Equal(wildcardHits, []string{"order.archived", "order.paid", "order.refunded"}) {
		t.Fatalf("wildcardHits = %v, want [order.archived order.paid order.refunded]", wildcardHits)
	}
	if sharedPhysical.ensureCount(OutboxCollection) != 1 {
		t.Fatalf("shared-primary EnsureCollection called %d times, want 1", sharedPhysical.ensureCount(OutboxCollection))
	}
}

func TestMultiReplicaAtomicClaimAndExpiredLeaseRecovery(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC))
	phys := newMemPhysicalStore("cluster-db")
	st := &memScopedStore{owner: "domains.orders", backend: phys}
	reg := newMemRegistry()
	reg.register("domains.orders", st)

	var mu sync.Mutex
	seen := map[string]int{}
	makeRelay := func() *Relay {
		subs := NewSubscriberCollection()
		_ = subs.AddSubscription(eventbusport.Subscription{
			ID:       "cluster.consumer",
			Topic:    "job.done",
			Consumer: "domains.worker",
			Handle: func(_ context.Context, ev eventbusport.Event) error {
				mu.Lock()
				seen[ev.ID]++
				mu.Unlock()
				return nil
			},
		})
		return New(Options{
			Registry:      reg,
			Subscribers:   subs,
			Clock:         clk,
			LeaseDuration: 10 * time.Second,
		})
	}

	r1 := makeRelay()
	r2 := makeRelay()
	pub, err := r1.BindPublisher(spi.ConsumerScope{ManifestID: "domains.orders"})
	if err != nil {
		t.Fatal(err)
	}

	const totalEvents = 24
	for i := range totalEvents {
		if err := pub.Publish(t.Context(), eventbusport.Event{
			ID:    fmt.Sprintf("evt-%02d", i),
			Topic: "job.done",
		}); err != nil {
			t.Fatal(err)
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = r1.SweepOnce(t.Context())
	}()
	go func() {
		defer wg.Done()
		_, _ = r2.SweepOnce(t.Context())
	}()
	wg.Wait()

	mu.Lock()
	if len(seen) != totalEvents {
		mu.Unlock()
		t.Fatalf("delivered %d unique events, want %d", len(seen), totalEvents)
	}
	for id, count := range seen {
		if count != 1 {
			mu.Unlock()
			t.Fatalf("event %s delivered %d times across replicas, want 1", id, count)
		}
	}
	mu.Unlock()

	// Simulate a crashed replica leaving an expired "processing" lease in _outbox_events.
	expiredRec := outboxRecord{
		DocID:         "evt-stuck",
		ID:            "evt-stuck",
		Topic:         "job.done",
		Producer:      "domains.orders",
		OccurredAt:    clk.Now().UnixMilli(),
		Status:        StatusProcessing,
		Attempts:      1,
		NextAttemptAt: clk.Now().UnixMilli(),
		LeaseUntil:    clk.Now().UnixMilli() + 10000,
		LeaseToken:    "dead-replica-token",
		CreatedAt:     clk.Now().UnixMilli(),
	}
	if err := st.Collection(OutboxCollection).InsertOne(t.Context(), expiredRec); err != nil {
		t.Fatal(err)
	}

	// While lease is still active, r2 must not reclaim it.
	if n, err := r2.SweepOnce(t.Context()); err != nil || n != 0 {
		t.Fatalf("active lease reclaimed early: (%d, %v)", n, err)
	}

	// Advance clock past LeaseUntil -> r2 reclaims and delivers cleanly.
	clk.Advance(11 * time.Second)
	if n, err := r2.SweepOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("expired lease recovery sweep = (%d, %v), want (1, nil)", n, err)
	}
	mu.Lock()
	gotStuck := seen["evt-stuck"]
	mu.Unlock()
	if gotStuck != 1 {
		t.Fatalf("evt-stuck delivered %d times, want 1", gotStuck)
	}
}

func TestCrossReplicaBrokerNudgeWakeup(t *testing.T) {
	phys := newMemPhysicalStore("shared-db")
	st := &memScopedStore{owner: "domains.orders", backend: phys}
	reg := newMemRegistry()
	reg.register("domains.orders", st)
	broker := newMemBroker()

	deliveredCh := make(chan eventbusport.Event, 1)
	subsB := NewSubscriberCollection()
	if err := subsB.AddSubscription(eventbusport.Subscription{
		ID:       "consumer.b",
		Topic:    "ping.sent",
		Consumer: "domains.ping",
		Handle: func(_ context.Context, ev eventbusport.Event) error {
			deliveredCh <- ev
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Replica A publishes (with broker); Replica B runs with a very long PollInterval
	// so fast delivery proves cross-replica broker wakeup on "eventbus:nudge" fired.
	relayA := New(Options{Registry: reg, Broker: broker, PollInterval: 30 * time.Second})
	relayB := New(Options{Registry: reg, Subscribers: subsB, Broker: broker, PollInterval: 30 * time.Second})

	app, err := host.New(host.Plan{
		Units: []host.Unit{{
			ID:      "system.eventbus.relay",
			Init:    relayB.Init,
			Start:   relayB.Start,
			Quiesce: relayB.Quiesce,
		}},
	}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	if broker.subscriberCount(NudgeChannel) != 1 {
		t.Fatalf("broker subscriber count = %d, want 1", broker.subscriberCount(NudgeChannel))
	}

	pubA, err := relayA.BindPublisher(spi.ConsumerScope{ManifestID: "domains.orders"})
	if err != nil {
		t.Fatal(err)
	}
	if err := pubA.Publish(t.Context(), eventbusport.Event{ID: "evt-nudge", Topic: "ping.sent"}); err != nil {
		t.Fatal(err)
	}

	select {
	case ev := <-deliveredCh:
		if ev.ID != "evt-nudge" {
			t.Fatalf("unexpected nudged event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cross-replica broker nudge wakeup")
	}

	if err := app.Stop(t.Context()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
	if broker.subscriberCount(NudgeChannel) != 0 {
		t.Fatalf("broker subscriber leaked after Stop: count=%d", broker.subscriberCount(NudgeChannel))
	}
}

func TestGracefulQuiesceDrainsInFlightWithZeroGoroutineLeaks(t *testing.T) {
	// Capture goroutine baseline after letting any prior test teardown settle.
	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()

	phys := newMemPhysicalStore("drain-db")
	st := &memScopedStore{owner: "domains.orders", backend: phys}
	reg := newMemRegistry()
	reg.register("domains.orders", st)
	broker := newMemBroker()

	handlerEntered := make(chan struct{})
	releaseHandler := make(chan struct{})
	var handledCount atomic.Int32

	subs := NewSubscriberCollection()
	if err := subs.AddSubscription(eventbusport.Subscription{
		ID:       "slow.consumer",
		Topic:    "work.item",
		Consumer: "domains.worker",
		Handle: func(_ context.Context, _ eventbusport.Event) error {
			if handledCount.Add(1) == 1 {
				close(handlerEntered)
				<-releaseHandler
			}
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	r := New(Options{
		Registry:     reg,
		Subscribers:  subs,
		Broker:       broker,
		PollInterval: 20 * time.Millisecond,
	})
	pub, err := r.BindPublisher(spi.ConsumerScope{ManifestID: "domains.orders"})
	if err != nil {
		t.Fatal(err)
	}

	app, err := host.New(host.Plan{
		Units: []host.Unit{{
			ID:      "system.eventbus.relay",
			Init:    r.Init,
			Start:   r.Start,
			Quiesce: r.Quiesce,
		}},
	}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := pub.Publish(t.Context(), eventbusport.Event{ID: "evt-inflight", Topic: "work.item"}); err != nil {
		t.Fatal(err)
	}
	<-handlerEntered

	// Enqueue a second event directly in the store while first is in-flight; Quiesce must not claim it.
	if err := st.Collection(OutboxCollection).InsertOne(t.Context(), outboxRecord{
		DocID:         "evt-after-quiesce",
		ID:            "evt-after-quiesce",
		Topic:         "work.item",
		Producer:      "domains.orders",
		OccurredAt:    time.Now().UTC().UnixMilli(),
		Status:        StatusPending,
		NextAttemptAt: 0,
		CreatedAt:     time.Now().UTC().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- app.Stop(context.Background())
	}()

	// Wait until Quiesce stops Publish admission.
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := pub.Publish(t.Context(), eventbusport.Event{Topic: "work.item"})
		if errors.Is(err, eventbusport.ErrPublisherClosed) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected ErrPublisherClosed after Quiesce began, got %v", err)
		}
		runtime.Gosched()
	}

	// Stop must NOT finish while the in-flight handler is still running.
	select {
	case err := <-stopDone:
		t.Fatalf("app.Stop returned before in-flight delivery completed: %v", err)
	default:
	}

	// Release in-flight handler and verify clean drain & settlement.
	close(releaseHandler)
	if err := <-stopDone; err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	if handledCount.Load() != 1 {
		t.Fatalf("handledCount = %d, want 1 (second event should not be claimed after Quiesce)", handledCount.Load())
	}

	var rec outboxRecord
	if err := st.Collection(OutboxCollection).FindOne(t.Context(), datastoreport.Eq("_id", "evt-inflight"), datastoreport.FindOneOptions{}, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusDelivered {
		t.Fatalf("in-flight event status = %q, want %q", rec.Status, StatusDelivered)
	}

	// Verify zero goroutine leaks (allow brief scheduler unwind).
	leakDeadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > baseGoroutines && time.Now().Before(leakDeadline) {
		runtime.Gosched()
		time.Sleep(5 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > baseGoroutines {
		t.Fatalf("goroutine leak detected: baseline=%d after=%d", baseGoroutines, after)
	}
}

func TestValidationAndDuplicateSubscribers(t *testing.T) {
	subs := NewSubscriberCollection()
	noop := func(context.Context, eventbusport.Event) error { return nil }

	if err := subs.AddSubscription(eventbusport.Subscription{ID: "", Topic: "a.b", Handle: noop}); err == nil {
		t.Fatal("expected error for empty ID")
	}
	if err := subs.AddSubscription(eventbusport.Subscription{ID: "s1", Topic: ".*", Handle: noop}); err == nil {
		t.Fatal("expected error for invalid topic pattern .*")
	}
	if err := subs.AddSubscription(eventbusport.Subscription{ID: "s1", Topic: "a.*.b", Handle: noop}); err == nil {
		t.Fatal("expected error for middle wildcard topic pattern")
	}
	if err := subs.AddSubscription(eventbusport.Subscription{ID: "s1", Topic: "a.b", Handle: nil}); err == nil {
		t.Fatal("expected error for nil handler")
	}
	if err := subs.AddSubscription(eventbusport.Subscription{ID: "s1", Topic: "a.b", MaxRetries: -1, Handle: noop}); err == nil {
		t.Fatal("expected error for negative MaxRetries")
	}
	if err := subs.AddSubscription(eventbusport.Subscription{ID: "s1", Topic: "a.b", Handle: noop}); err != nil {
		t.Fatalf("unexpected error adding valid subscription: %v", err)
	}
	if err := subs.AddSubscription(eventbusport.Subscription{ID: "s1", Topic: "a.c", Handle: noop}); !errors.Is(err, eventbusport.ErrDuplicateSubscriber) {
		t.Fatalf("expected ErrDuplicateSubscriber, got %v", err)
	}
}

func TestMultiBinaryNoStealPerSubscriberTrackingAndHandlerTimeout(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	phys := newMemPhysicalStore("shared-sqlite")
	producerStore := &memScopedStore{owner: "domains.videos", backend: phys}
	reg := newMemRegistry()
	reg.register("domains.videos", producerStore)

	// 1. serverRelay has 0 local subscribers registered (publisher-only binary).
	serverRelay := New(Options{
		Registry:     reg,
		Subscribers:  NewSubscriberCollection(),
		Clock:        clk,
		PollInterval: 10 * time.Millisecond,
	})
	pub, err := serverRelay.BindPublisher(spi.ConsumerScope{ManifestID: "domains.videos"})
	if err != nil {
		t.Fatal(err)
	}

	if err := pub.Publish(t.Context(), eventbusport.Event{ID: "ev-video-1", Topic: "video.published"}); err != nil {
		t.Fatal(err)
	}
	if err := pub.Publish(t.Context(), eventbusport.Event{ID: "ev-commerce-1", Topic: "commerce.settled"}); err != nil {
		t.Fatal(err)
	}

	// Sweeping on publisher-only server binary must NEVER claim or mark events StatusUnrouted.
	if n, err := serverRelay.SweepOnce(t.Context()); err != nil || n != 0 {
		t.Fatalf("0-subscriber serverRelay.SweepOnce = (%d, %v), want (0, nil)", n, err)
	}

	// 2. mediaWorker subscribes ONLY to "video.*" with two handlers (one fast non-dedup, one flaky)
	// plus a slow-timeout topic "video.hung". It must NEVER claim "commerce.settled".
	var fastRuns, flakyRuns atomic.Int32
	mediaSubs := NewSubscriberCollection()
	if err := mediaSubs.AddSubscription(eventbusport.Subscription{
		ID:       "media.fast",
		Topic:    "video.published",
		Consumer: "domains.search",
		Handle: func(_ context.Context, _ eventbusport.Event) error {
			fastRuns.Add(1)
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := mediaSubs.AddSubscription(eventbusport.Subscription{
		ID:       "media.flaky",
		Topic:    "video.*",
		Consumer: "domains.feed",
		Handle: func(_ context.Context, ev eventbusport.Event) error {
			if ev.Topic == "video.hung" {
				return nil
			}
			if flakyRuns.Add(1) == 1 {
				return errors.New("transient downstream error")
			}
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := mediaSubs.AddSubscription(eventbusport.Subscription{
		ID:         "media.hung",
		Topic:      "video.hung",
		Consumer:   "domains.transcode",
		MaxRetries: 1,
		Handle: func(hCtx context.Context, _ eventbusport.Event) error {
			<-hCtx.Done()
			return hCtx.Err()
		},
	}); err != nil {
		t.Fatal(err)
	}

	mediaRelay := New(Options{
		Registry:       reg,
		Subscribers:    mediaSubs,
		Clock:          clk,
		BaseBackoff:    time.Second,
		HandlerTimeout: 40 * time.Millisecond,
	})

	// Sweep #1 on mediaRelay: claims ev-video-1 (NOT ev-commerce-1); media.fast succeeds, media.flaky fails once.
	if n, err := mediaRelay.SweepOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("mediaRelay SweepOnce #1 = (%d, %v), want (1, nil)", n, err)
	}
	if fastRuns.Load() != 1 || flakyRuns.Load() != 1 {
		t.Fatalf("after attempt 1: fast=%d flaky=%d, want 1,1", fastRuns.Load(), flakyRuns.Load())
	}

	// Sweep #2 after backoff: media.fast (even with Deduplicate=false!) is skipped via deliveredSubs, media.flaky succeeds!
	clk.Advance(3 * time.Second)
	if n, err := mediaRelay.SweepOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("mediaRelay SweepOnce #2 = (%d, %v), want (1, nil)", n, err)
	}
	if fastRuns.Load() != 1 || flakyRuns.Load() != 2 {
		t.Fatalf("per-subscriber tracking failed: fast=%d flaky=%d, want 1,2", fastRuns.Load(), flakyRuns.Load())
	}

	// Verify ev-commerce-1 is STILL pending untouched for commerceWorker!
	var commerceRec outboxRecord
	if err := producerStore.Collection(OutboxCollection).FindOne(t.Context(), datastoreport.Eq("_id", "ev-commerce-1"), datastoreport.FindOneOptions{}, &commerceRec); err != nil {
		t.Fatal(err)
	}
	if commerceRec.Status != StatusPending || commerceRec.Attempts != 0 {
		t.Fatalf("ev-commerce-1 was stolen by mediaRelay: %+v", commerceRec)
	}

	// 3. Verify bounded per-handler timeout cancels a hung handler promptly without stalling SweepOnce.
	if err := pub.Publish(t.Context(), eventbusport.Event{ID: "ev-hung-1", Topic: "video.hung"}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if n, err := mediaRelay.SweepOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("hung handler SweepOnce = (%d, %v), want (1, nil)", n, err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("expected 40ms HandlerTimeout to abort hung handler promptly, took %v", elapsed)
	}
	var hungRec outboxRecord
	if err := producerStore.Collection(OutboxCollection).FindOne(t.Context(), datastoreport.Eq("_id", "ev-hung-1"), datastoreport.FindOneOptions{}, &hungRec); err != nil {
		t.Fatal(err)
	}
	if hungRec.Status != StatusDeadLetter {
		t.Fatalf("expected timed-out MaxRetries=1 event to settle in dead_letter, got %+v", hungRec)
	}
}
