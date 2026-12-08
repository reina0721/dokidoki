package eventbus_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/eventbus"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type unitSink struct {
	units []host.Unit
}

func (u *unitSink) Add(unit host.Unit) error {
	u.units = append(u.units, unit)
	return nil
}

type stubStore struct {
	owner string
	id    string
	mu    sync.Mutex
	cols  map[string]map[string]datastoreport.Document
}

func newStubStore(owner, id string) *stubStore {
	return &stubStore{
		owner: owner,
		id:    id,
		cols:  map[string]map[string]datastoreport.Document{},
	}
}

func (s *stubStore) Owner() string        { return s.owner }
func (s *stubStore) StoreID() string      { return s.id }
func (s *stubStore) ActiveDriver() string { return "memory" }
func (s *stubStore) Collection(name string) datastoreport.Collection {
	return &stubCollection{store: s, name: name}
}
func (s *stubStore) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (s *stubStore) DetachTx(ctx context.Context) context.Context { return ctx }
func (s *stubStore) NextSequence(context.Context, string, int64) (int64, error) {
	return 1, nil
}
func (s *stubStore) EnsureSequenceAtLeast(_ context.Context, _ string, floor int64) (int64, error) {
	return floor, nil
}
func (s *stubStore) Inspect(_ context.Context, name string) (datastoreport.CollectionStats, error) {
	return datastoreport.CollectionStats{Name: name}, nil
}
func (s *stubStore) ListCollections(context.Context) ([]string, error) { return nil, nil }
func (s *stubStore) ScanCollection(context.Context, string, int, func([]datastoreport.RawDoc) error) error {
	return nil
}
func (s *stubStore) UpsertRawBatch(context.Context, string, []datastoreport.RawDoc) error {
	return nil
}
func (s *stubStore) Ping(context.Context) error { return nil }

type stubCollection struct {
	store *stubStore
	name  string
}

func (c *stubCollection) Name() string { return c.name }
func (c *stubCollection) InsertOne(_ context.Context, doc any) error {
	encoded, err := datastoreport.EncodeDoc(doc)
	if err != nil {
		return err
	}
	id := datastoreport.EnsureDocID(encoded, "_id")
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	if c.store.cols[c.name] == nil {
		c.store.cols[c.name] = map[string]datastoreport.Document{}
	}
	if _, exists := c.store.cols[c.name][id]; exists {
		return datastoreport.ErrDuplicateKey
	}
	c.store.cols[c.name][id] = datastoreport.CloneDoc(encoded)
	return nil
}
func (c *stubCollection) InsertMany(context.Context, []any, bool) error {
	return datastoreport.ErrNotSupported
}
func (c *stubCollection) FindOne(_ context.Context, filter datastoreport.Filter, opts datastoreport.FindOneOptions, out any) error {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	var list []datastoreport.Document
	for _, d := range c.store.cols[c.name] {
		ok, err := datastoreport.MatchFilter(d, filter)
		if err != nil {
			return err
		}
		if ok {
			list = append(list, datastoreport.CloneDoc(d))
		}
	}
	if len(list) == 0 {
		return datastoreport.ErrNotFound
	}
	datastoreport.SortDocs(list, opts.Sort)
	return datastoreport.DecodeDoc(list[0], out)
}
func (c *stubCollection) Find(context.Context, datastoreport.Filter, datastoreport.FindOptions, any) error {
	return datastoreport.ErrNotSupported
}
func (c *stubCollection) Count(_ context.Context, filter datastoreport.Filter) (int64, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	var n int64
	for _, d := range c.store.cols[c.name] {
		ok, err := datastoreport.MatchFilter(d, filter)
		if err != nil {
			return 0, err
		}
		if ok {
			n++
		}
	}
	return n, nil
}
func (c *stubCollection) UpdateOne(_ context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, _ bool) (datastoreport.UpdateResult, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.cols[c.name]
	for _, id := range slices.Sorted(maps.Keys(col)) {
		ok, err := datastoreport.MatchFilter(col[id], filter)
		if err != nil {
			return datastoreport.UpdateResult{}, err
		}
		if !ok {
			continue
		}
		cp := datastoreport.CloneDoc(col[id])
		changed, err := datastoreport.ApplyMutation(cp, mutation, false)
		if err != nil {
			return datastoreport.UpdateResult{}, err
		}
		if changed {
			col[id] = cp
			return datastoreport.UpdateResult{Matched: 1, Modified: 1}, nil
		}
		return datastoreport.UpdateResult{Matched: 1}, nil
	}
	return datastoreport.UpdateResult{}, nil
}
func (c *stubCollection) UpdateMany(context.Context, datastoreport.Filter, datastoreport.Mutation) (datastoreport.UpdateResult, error) {
	return datastoreport.UpdateResult{}, datastoreport.ErrNotSupported
}
func (c *stubCollection) ReplaceOne(context.Context, datastoreport.Filter, any, bool) (datastoreport.UpdateResult, error) {
	return datastoreport.UpdateResult{}, datastoreport.ErrNotSupported
}
func (c *stubCollection) FindOneAndUpdate(_ context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, opts datastoreport.FindOneAndUpdateOptions, out any) error {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.cols[c.name]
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
		return datastoreport.ErrNotFound
	}
	datastoreport.SortDocs(matched, opts.Sort)
	before := matched[0]
	id, _ := before["_id"].(string)
	after := datastoreport.CloneDoc(before)
	if _, err := datastoreport.ApplyMutation(after, mutation, false); err != nil {
		return err
	}
	col[id] = after
	if opts.ReturnAfter {
		return datastoreport.DecodeDoc(after, out)
	}
	return datastoreport.DecodeDoc(before, out)
}
func (c *stubCollection) FindOneAndReplace(context.Context, datastoreport.Filter, any, datastoreport.FindOneAndUpdateOptions, any) error {
	return datastoreport.ErrNotSupported
}
func (c *stubCollection) FindOneAndDelete(context.Context, datastoreport.Filter, datastoreport.FindOneOptions, any) error {
	return datastoreport.ErrNotSupported
}
func (c *stubCollection) DeleteOne(context.Context, datastoreport.Filter) (int64, error) {
	return 0, datastoreport.ErrNotSupported
}
func (c *stubCollection) DeleteMany(context.Context, datastoreport.Filter) (int64, error) {
	return 0, datastoreport.ErrNotSupported
}
func (c *stubCollection) BulkWrite(context.Context, []datastoreport.BulkOp, bool) (datastoreport.BulkResult, error) {
	return datastoreport.BulkResult{}, datastoreport.ErrNotSupported
}
func (c *stubCollection) AggregateGroup(context.Context, datastoreport.GroupQuery, any) error {
	return datastoreport.ErrNotSupported
}

type stubRegistry struct {
	stores map[string]datastoreport.Store
}

func (r *stubRegistry) ActiveStores() []datastoreport.Store {
	keys := slices.Sorted(maps.Keys(r.stores))
	out := make([]datastoreport.Store, 0, len(keys))
	for _, k := range keys {
		out = append(out, r.stores[k])
	}
	return out
}

func (r *stubRegistry) StoreForScope(scope spi.ConsumerScope) (datastoreport.Store, error) {
	st, ok := r.stores[scope.ManifestID]
	if !ok {
		return nil, datastoreport.ErrNotFound
	}
	return st, nil
}

func TestExtensionManifestValid(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("manifestfile.Read(extension.json): %v", err)
	}
	if m.Format != spi.NamedFormat || m.ID != "system.eventbus" || len(m.Units) != 2 || m.Units[0].ID != "system.eventbus.schema" {
		t.Fatalf("unexpected manifest header: %+v", m)
	}
	u := m.Units[1]
	if u.ID != "system.eventbus.relay" || u.Register != "Register" || u.UnitSink != "in.Units" {
		t.Fatalf("unexpected unit declaration: %+v", u)
	}
	if err := u.ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings failed: %v", err)
	}
	for _, need := range u.Requires {
		if need.Optional && need.Fallback == "" {
			t.Fatalf("optional require %q missing explicit fallback", need.Name)
		}
	}
}

func TestRegisterEndToEndHostLifecycle(t *testing.T) {
	if _, err := eventbus.Register(eventbus.Inputs{}); err == nil {
		t.Fatal("expected error when Registry and Units are nil")
	}

	producerStore := newStubStore("domains.orders", "primary")
	consumerStore := newStubStore("domains.notify", "notify-db")
	reg := &stubRegistry{
		stores: map[string]datastoreport.Store{
			"domains.orders": producerStore,
			"domains.notify": consumerStore,
		},
	}

	deliveredCh := make(chan eventbusport.Event, 1)
	subs := eventbus.NewSubscribers()
	sub := eventbusport.Subscription{
		ID:          "notify.order",
		Topic:       "order.*",
		Consumer:    "domains.notify",
		Deduplicate: true,
		Handle: func(_ context.Context, ev eventbusport.Event) error {
			deliveredCh <- ev
			return nil
		},
	}
	if subs.SubscriptionID(sub) != "notify.order" {
		t.Fatalf("SubscriptionID = %q, want notify.order", subs.SubscriptionID(sub))
	}
	if err := subs.AddScopedSubscription(spi.ConsumerScope{ManifestID: "domains.notify", Group: "comms"}, sub); err != nil {
		t.Fatalf("AddScopedSubscription: %v", err)
	}

	wakeups := eventbus.NewWakeupBrokers()
	if err := wakeups.AddWakeupBroker(eventbus.WakeupBrokerEntry{ID: "empty"}); err == nil {
		t.Fatal("expected error for nil wakeup broker")
	}

	units := &unitSink{}
	out, err := eventbus.Register(eventbus.Inputs{
		Units:         units,
		Registry:      reg,
		Subscribers:   subs,
		WakeupBrokers: wakeups,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(units.units) != 1 || units.units[0].ID != "system.eventbus.relay" {
		t.Fatalf("unexpected registered units: %+v", units.units)
	}

	pub, err := out.BindPublisher(spi.ConsumerScope{ManifestID: "domains.orders", Group: "commerce"})
	if err != nil {
		t.Fatalf("BindPublisher: %v", err)
	}

	app, err := host.New(host.Plan{Units: units.units}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	if err := pub.Publish(t.Context(), eventbusport.Event{
		Topic:   "order.shipped",
		Payload: json.RawMessage(`{"tracking":"TRK-1"}`),
	}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	select {
	case ev := <-deliveredCh:
		if ev.Topic != "order.shipped" || ev.Producer != "domains.orders" {
			t.Fatalf("unexpected delivered event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event delivery")
	}

	// Wait briefly for post-handler outbox settlement to record delivered status.
	deadline := time.Now().Add(2 * time.Second)
	for {
		stats, err := out.Stats(t.Context())
		if err != nil {
			t.Fatalf("Stats: %v", err)
		}
		if stats.DeliveredCount == 1 && stats.PendingCount == 0 && stats.DeadLetterCount == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected DeliveredCount=1, got %+v", stats)
		}
		time.Sleep(5 * time.Millisecond)
	}

	if err := app.Stop(t.Context()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
	if err := pub.Publish(t.Context(), eventbusport.Event{Topic: "order.after-stop"}); !errors.Is(err, eventbusport.ErrPublisherClosed) {
		t.Fatalf("expected ErrPublisherClosed after Stop, got %v", err)
	}
}
