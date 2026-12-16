package relay

import (
	"context"
	"errors"
	"testing"

	ds "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	bus "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestScopedRelayPersistence(t *testing.T) {
	ctx := t.Context()
	producer := spi.ConsumerScope{ManifestID: "test.source"}
	consumer := spi.ConsumerScope{ManifestID: "test.sink"}
	stores := datastoretest.NewStores(t, []spi.ConsumerScope{producer, consumer},
		datastoretest.ScopedSchema{Scope: spi.ConsumerScope{ManifestID: "system.eventbus"}, Schema: Schema()},
		datastoretest.ScopedSchema{Scope: consumer, Schema: ds.SchemaSpec{ID: "effects", Collections: []ds.CollectionSpec{{Name: "effects"}}}})
	reg := newMemRegistry()
	for owner, st := range stores {
		reg.register(owner, st)
	}
	src, dst := stores[producer.ManifestID], stores[consumer.ManifestID]
	subs := NewSubscriberCollection()
	calls := 0
	sub := bus.Subscription{ID: "test.good", Topic: "sent", Consumer: "sink", Deduplicate: true, Handle: func(tx context.Context, ev bus.Event) error {
		calls++
		if transaction.OwnerFrom(tx) != consumer.ManifestID {
			t.Error("missing consumer transaction")
		}
		if err := dst.Collection("effects").InsertOne(tx, ds.Document{"_id": ev.ID}); err != nil {
			return err
		}
		if calls == 1 {
			return errors.New("abort")
		}
		return nil
	}}
	if err := subs.AddScopedSubscription(consumer, sub); err != nil {
		t.Fatal(err)
	}
	r := New(Options{Registry: reg, Subscribers: subs})
	if err := r.Init(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []ds.CollectionSpec{OutboxCollectionSpec(), InboxCollectionSpec()} {
		stats, err := src.Inspect(ctx, spec.Name)
		if err != nil {
			t.Fatal(err)
		}
		for _, idx := range spec.Indexes {
			found := false
			for _, got := range stats.Indexes {
				if got.Name == idx.Name && got.Unique == idx.Unique {
					found = true
				}
			}
			if !found {
				t.Errorf("missing %s on %s: %+v", idx.Name, src.ActiveDriver(), stats)
			}
		}
	}
	pub, err := r.BindPublisher(producer)
	if err != nil {
		t.Fatal(err)
	}
	id := ds.NewID()
	ev := bus.Event{ID: id, Topic: "none"}
	abort := errors.New("abort publish")
	if err := src.WithinTx(ctx, func(tx context.Context) error {
		if err := pub.Publish(tx, ev); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err := src.WithinTx(ctx, func(tx context.Context) error { return pub.Publish(tx, ev) }); err != nil {
		t.Fatal(err)
	}
	if n, err := r.SweepOnce(ctx); err != nil || n != 0 {
		t.Fatalf("SweepOnce with no matching local topic = (%d, %v), want (0, nil)", n, err)
	}
	stats, err := r.Stats(ctx)
	if err != nil || stats.PendingCount < 1 || stats.UnroutedCount != 0 || stats.DeliveredCount != 0 {
		t.Errorf("unmatched topic must remain pending for sibling worker binaries: %+v %v", stats, err)
	}
	var row outboxRecord
	if err := src.Collection(OutboxCollection).FindOne(ctx, ds.Eq("_id", id), ds.FindOneOptions{}, &row); err != nil || row.Status != StatusPending || row.DeliveredAt != 0 {
		t.Errorf("unmatched topic must stay pending: %+v %v", row, err)
	}
	scoped := ScopedSubscription{Scope: consumer, Sub: sub}
	ev.Topic = "sent"
	if err := r.deliverToSubscriber(ctx, src, scoped, ev); err == nil {
		t.Fatal("expected rollback")
	}
	if n, err := dst.Collection("effects").Count(ctx, ds.Eq("_id", id)); err != nil || n != 0 {
		t.Errorf("consumer mutation escaped: %d %v", n, err)
	}
	for range 2 {
		if err := r.deliverToSubscriber(ctx, src, scoped, ev); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("handler calls %d", calls)
	}
	scoped.Scope.ManifestID = "missing"
	if err := r.deliverToSubscriber(ctx, src, scoped, ev); err == nil || calls != 2 {
		t.Fatal("missing inbox store must fail closed")
	}
}

func TestRelaySettlesMigratedProducerAndBackfillsLegacyInbox(t *testing.T) {
	ctx := t.Context()
	p1Scope := spi.ConsumerScope{ManifestID: "domains.p1"}
	p2Scope := spi.ConsumerScope{ManifestID: "domains.p2"}
	cScope := spi.ConsumerScope{ManifestID: "domains.consumer"}

	s1 := newMemPhysicalStore("store_1")
	s2 := newMemPhysicalStore("store_2")
	p1StoreS1 := &memScopedStore{owner: p1Scope.ManifestID, backend: s1}
	p2StoreS1 := &memScopedStore{owner: p2Scope.ManifestID, backend: s1}
	p1StoreS2 := &memScopedStore{owner: p1Scope.ManifestID, backend: s2}
	cStore := &memScopedStore{owner: cScope.ManifestID, backend: s1}

	for _, st := range []*memScopedStore{p1StoreS1, p1StoreS2, cStore} {
		if err := st.EnsureCollection(ctx, OutboxCollectionSpec()); err != nil {
			t.Fatal(err)
		}
		if err := st.EnsureCollection(ctx, InboxCollectionSpec()); err != nil {
			t.Fatal(err)
		}
	}

	// Seed a legacy _inbox_processed row lacking "owner" field before relay starts.
	if err := cStore.Collection(InboxCollection).InsertOne(ctx, ds.Document{
		"_id":         inboxDocID("legacy-sink", "ev-old"),
		"consumer":    "legacy-sink",
		"eventId":     "ev-old",
		"topic":       "p1.created",
		"processedAt": int64(1000),
	}); err != nil {
		t.Fatal(err)
	}

	reg := newMemRegistry()
	// Register p2 BEFORE p1 on store_1 so uniqueActiveStores claims via p2's handle (still on store_1).
	reg.register(p2Scope.ManifestID, p2StoreS1)
	reg.register(p1Scope.ManifestID, p1StoreS1)
	reg.register(cScope.ManifestID, cStore)

	subs := NewSubscriberCollection()
	if err := subs.AddScopedSubscription(cScope, bus.Subscription{
		ID:          "sub.legacy",
		Topic:       "p1.created",
		Consumer:    "legacy-sink",
		Deduplicate: true,
		Handle: func(_ context.Context, ev bus.Event) error {
			// Simulate live migration of p1 from store_1 to store_2 mid-delivery!
			s1.mu.Lock()
			copied := ds.CloneDoc(s1.cols[OutboxCollection][ev.ID])
			s1.mu.Unlock()
			s2.mu.Lock()
			s2.cols[OutboxCollection][ev.ID] = copied
			s2.mu.Unlock()
			reg.register(p1Scope.ManifestID, p1StoreS2)
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	r := New(Options{Registry: reg, Subscribers: subs})
	if err := r.Init(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}

	// Verify legacy inbox row got its missing "owner" backfilled on Init!
	var legacy inboxRecord
	if err := cStore.Collection(InboxCollection).FindOne(ctx, ds.Eq("_id", inboxDocID("legacy-sink", "ev-old")), ds.FindOneOptions{}, &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.Owner != cScope.ManifestID {
		t.Fatalf("legacy inbox row missing owner backfill: got %q want %q", legacy.Owner, cScope.ManifestID)
	}

	pub, err := r.BindPublisher(p1Scope)
	if err != nil {
		t.Fatal(err)
	}
	evID := ds.NewID()
	if err := p1StoreS1.WithinTx(ctx, func(tx context.Context) error {
		return pub.Publish(tx, bus.Event{ID: evID, Topic: "p1.created"})
	}); err != nil {
		t.Fatal(err)
	}

	if n, err := r.SweepOnce(ctx); err != nil || n != 1 {
		t.Fatalf("SweepOnce: n=%d err=%v", n, err)
	}
	var migrated outboxRecord
	if err := p1StoreS2.Collection(OutboxCollection).FindOne(ctx, ds.Eq("_id", evID), ds.FindOneOptions{}, &migrated); err != nil {
		t.Fatalf("read migrated outbox row on store_2: %v", err)
	}
	if migrated.Status != StatusDelivered {
		t.Fatalf("migrated outbox row on store_2 was NOT settled: status=%q (expected %q)", migrated.Status, StatusDelivered)
	}
}
