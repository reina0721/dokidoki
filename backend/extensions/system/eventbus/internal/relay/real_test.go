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
	if _, err := r.SweepOnce(ctx); err != nil {
		t.Fatal(err)
	}
	stats, err := r.Stats(ctx)
	if err != nil || stats.UnroutedCount < 1 || stats.DeliveredCount != 0 {
		t.Errorf("unrouted stats: %+v %v", stats, err)
	}
	var row outboxRecord
	if err := src.Collection(OutboxCollection).FindOne(ctx, ds.Eq("_id", id), ds.FindOneOptions{}, &row); err != nil || row.Status != "unrouted" || row.DeliveredAt != 0 {
		t.Errorf("no subscribers: %+v %v", row, err)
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
