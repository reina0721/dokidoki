//go:build mongodb

package ctrlbackend

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func mongoReplica(t *testing.T) *MongoBackend {
	t.Helper()
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("DOKIDOKI_TEST_MONGODB_URI must be set when running -tags mongodb")
	}
	b := NewMongoBackend(storage.Endpoint{URI: uri, Database: "ctrl_test_" + strings.ToLower(rand.Text())})
	if err := b.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := b.db.Drop(ctx); err != nil {
			t.Error(err)
		}
		if err := b.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	return b
}

func TestMongoJournalRollbackAndConcurrentWriters(t *testing.T) {
	b := mongoReplica(t)
	ctx := t.Context()
	if _, err := b.db.Collection(mongoChangeEventsCol).InsertOne(ctx, bson.M{"seq": int64(1)}); err != nil {
		t.Fatal(err)
	}
	sample := runtimecfg.NamespaceRecord{Namespace: "sample", Version: 1, RawJSON: []byte("{}")}
	rev := runtimecfg.NamespaceRevision{Namespace: "sample", Version: 1, RawJSON: sample.RawJSON}
	if _, err := b.SaveNamespace(ctx, sample, rev, nil, runtimecfg.ReloadHot); err == nil {
		t.Fatal("missing injected journal collision")
	}
	if _, ok, err := b.GetNamespace(ctx, "sample"); err != nil || ok {
		t.Errorf("uncommitted namespace visible: %v %v", ok, err)
	}
	if _, ok, err := b.GetNamespaceRevision(ctx, "sample", 1); err != nil || ok {
		t.Errorf("uncommitted revision visible: %v %v", ok, err)
	}
	if _, err := b.db.Collection(mongoChangeEventsCol).DeleteOne(ctx, bson.M{"seq": 1}); err != nil {
		t.Fatal(err)
	}
	const n = 12
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			key := fmt.Sprintf("flag-%d", i)
			_, err := b.InsertFlag(ctx, runtimecfg.FeatureFlag{Key: key, Version: 1}, runtimecfg.FeatureFlagRevision{Key: key, Version: 1, Action: "create"})
			if err != nil {
				t.Errorf("concurrent insert: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()
	events, err := b.ListChangeEventsSince(ctx, 0, 256)
	if err != nil || len(events) != n {
		t.Fatalf("committed %d/%d changes: %v", len(events), n, err)
	}
	for i, ev := range events {
		if ev.Seq != int64(i+1) {
			t.Fatalf("sequence hole after rollback: first seq=%d", ev.Seq)
		}
		if _, found, err := b.GetFlag(ctx, ev.TargetKey); err != nil || !found {
			t.Fatalf("event without state: %+v %v", ev, err)
		}
	}
}

func TestMongoChangeStreamReopensAfterInvalidation(t *testing.T) {
	b := mongoReplica(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	done := make(chan error, 1)
	wakeup := make(chan int64, 8)
	go func() {
		done <- b.WatchPush(ctx, func(seq int64) {
			select {
			case wakeup <- seq:
			case <-ctx.Done():
			}
		})
		close(done)
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	wait := func(want int64) {
		t.Helper()
		for {
			select {
			case got := <-wakeup:
				if got == want {
					return
				}
			case err := <-done:
				t.Fatalf("watch stopped before wakeup %d: %v", want, err)
			case <-ctx.Done():
				t.Fatalf("watch did not resume: %v", ctx.Err())
			}
		}
	}
	wait(0)
	col := b.db.Collection(mongoChangeEventsCol)
	if err := col.Drop(ctx); err != nil {
		t.Fatal(err)
	}
	// A fresh subscription triggers a catch-up before any new writes.
	wait(0)
	if _, err := col.InsertOne(ctx, bson.M{"seq": int64(17)}); err != nil {
		t.Fatal(err)
	}
	wait(17)
}
