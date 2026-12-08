//go:build mongodb

package driver

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSequenceScanner(t *testing.T) {
	b, _ := openTestBackend(t)
	ctx := t.Context()
	owner := "owner-" + datastore.NewID()
	other := owner + "-other"

	scan, ok := any(b).(datastore.SequenceScanner)
	if !ok {
		t.Fatal("no owner sequence scan")
	}
	if _, err := b.NextSequence(ctx, other, "id-001", 700); err != nil {
		t.Fatal(err)
	}
	const n = 263
	if err := b.WithinTx(ctx, owner, func(tx context.Context) error {
		for i := 1; i <= n; i++ {
			if _, err := b.EnsureSequenceAtLeast(tx, owner, fmt.Sprintf("id-%03d", i), int64(i)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int64{}
	if err := scan.ScanSequences(ctx, owner, func(key string, value int64) error {
		if _, ok := seen[key]; ok {
			return fmt.Errorf("duplicate sequence %s", key)
		}
		seen[key] = value
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != n {
		t.Fatalf("got %d sequences, want %d", len(seen), n)
	}
	for i := 1; i <= n; i++ {
		if v := seen[fmt.Sprintf("id-%03d", i)]; v != int64(i) {
			t.Fatalf("id-%03d=%d", i, v)
		}
	}
	stop := errors.New("stop scanning")
	if err := scan.ScanSequences(ctx, owner, func(string, int64) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("callback error lost: %v", err)
	}
	if err := b.WithinTx(ctx, other, func(tx context.Context) error {
		return scan.ScanSequences(tx, owner, func(string, int64) error { return nil })
	}); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
		t.Fatalf("cross-owner scan: %v", err)
	}
}

func TestMongoLegacySequence(t *testing.T) {
	b, _ := openTestBackend(t)
	ctx := t.Context()
	if _, err := b.db.Collection(sequencesCollection).InsertOne(ctx, bson.M{"_id": "legacy", "value": int64(120)}); err != nil {
		t.Fatal(err)
	}
	if v, err := b.NextSequence(ctx, "a", "legacy", 1); err != nil || v != 121 {
		t.Fatalf("inherit: %d %v", v, err)
	}
	if v, err := b.EnsureSequenceAtLeast(ctx, "b", "legacy", 0); err != nil || v != 120 {
		t.Errorf("owner b inherited another owner's value: %d %v", v, err)
	}
	if v, err := b.NextSequence(ctx, "b", "legacy", 1); err != nil || v != 121 {
		t.Errorf("isolated owner b: %d %v", v, err)
	}
	abort := errors.New("abort sequence")
	if err := b.WithinTx(ctx, "a", func(tx context.Context) error {
		if _, err := b.EnsureSequenceAtLeast(tx, "a", "legacy", 800); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if v, err := b.EnsureSequenceAtLeast(ctx, "a", "legacy", 0); err != nil || v != 121 {
		t.Errorf("rollback: %d %v", v, err)
	}
}

func TestMongoLegacySequenceConcurrentInitialization(t *testing.T) {
	b, _ := openTestBackend(t)
	ctx := t.Context()
	if _, err := b.sequences().InsertMany(ctx, []any{
		bson.M{"_id": "z", "value": int64(500)}, bson.M{"_id": "a", "value": int64(12)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.NextSequence(ctx, "other", "z", 999); err != nil {
		t.Fatal(err)
	}
	const workers = 16
	type result struct {
		value int64
		err   error
	}
	start := make(chan struct{})
	done := make(chan result, workers)
	for range workers {
		go func() {
			<-start
			v, err := b.NextSequence(ctx, "owner", "z", 1)
			done <- result{v, err}
		}()
	}
	close(start)
	values := map[int64]bool{}
	for range workers {
		r := <-done
		if r.err != nil || r.value < 501 || r.value > 500+workers || values[r.value] {
			t.Errorf("unexpected allocation %+v", r)
		}
		values[r.value] = true
	}
	if _, err := b.NextSequence(ctx, "owner", "m", 3); err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := b.ScanSequences(ctx, "owner", func(k string, v int64) error {
		got = append(got, fmt.Sprintf("%s=%d", k, v))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[a=12 m=3 z=516]" {
		t.Fatalf("merged cursor %v", got)
	}
}

func TestMongoWithinTxConcurrentFirstSequenceInit(t *testing.T) {
	b, _ := openTestBackend(t)
	ctx := t.Context()
	owner := "txseq-" + datastore.NewID()
	const workers = 8
	start := make(chan struct{})
	type result struct {
		val int64
		err error
	}
	results := make(chan result, workers)
	for range workers {
		go func() {
			<-start
			var v int64
			var err error
			for attempt := 0; attempt < 6; attempt++ {
				err = b.WithinTx(ctx, owner, func(tx context.Context) error {
					var nextErr error
					v, nextErr = b.NextSequence(tx, owner, "fresh-key", 1)
					return nextErr
				})
				if !errors.Is(err, datastore.ErrSequenceRace) {
					break
				}
			}
			results <- result{val: v, err: err}
		}()
	}
	close(start)
	seen := map[int64]bool{}
	for range workers {
		r := <-results
		if r.err != nil {
			t.Fatalf("concurrent WithinTx first sequence init failed: %v", r.err)
		}
		if r.val < 1 || r.val > workers || seen[r.val] {
			t.Fatalf("invalid or duplicate allocated sequence value: %+v", r)
		}
		seen[r.val] = true
	}
}
