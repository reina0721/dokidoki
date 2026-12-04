package indexrepair

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestMissingVideoWorkerWaitsForTransactionOutcomeBeforeExternalEffect(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	src := mongoadapters.ForDatabase(db)
	owner := New(src.Connection(), Defaults())
	if err := owner.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateCollection(ctx, "videos"); err != nil {
		t.Fatal(err)
	}
	const id = int64(32)
	marked := make(chan struct{})
	release := make(chan struct{})
	var proceed sync.Once
	defer proceed.Do(func() { close(release) })
	mainDone := make(chan error, 1)
	go func() {
		mainDone <- src.Within(ctx, func(tx context.Context) error {
			if _, err := db.Collection("videos").InsertOne(tx, bson.M{"_id": id, "pendingReview": false}); err != nil {
				return err
			}
			if err := owner.Fence(tx, id); err != nil {
				return err
			}
			if _, err := owner.Intent(tx, id); err != nil {
				return err
			}
			close(marked)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	select {
	case <-marked:
	case err := <-mainDone:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	due(t, db, id)
	lease, ok, err := owner.Claim(ctx)
	if err != nil || !ok {
		t.Fatal("missing claim", err)
	}
	firstRead := make(chan struct{})
	var sawOld sync.Once
	var visible bool
	reconcile := func() error {
		return src.Within(ctx, func(tx context.Context) error {
			row := db.Collection("videos").FindOne(tx, bson.M{"_id": id})
			missing := errors.Is(row.Err(), mongo.ErrNoDocuments)
			if row.Err() != nil && !missing {
				return row.Err()
			}
			if missing {
				sawOld.Do(func() { close(firstRead) })
			}
			if err := owner.Fence(tx, id); err != nil {
				return err
			}
			ok, err := owner.Owns(tx, lease)
			if err != nil || !ok {
				return errors.New("lost test lease")
			}
			visible = !missing // Stand-in records the decision after acquiring the same transactional fence.
			return nil
		})
	}
	finished := make(chan error, 1)
	go func() { finished <- reconcile() }()
	select {
	case <-firstRead:
	case err := <-finished:
		t.Fatal("worker acted before the main result", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	proceed.Do(func() { close(release) })
	if err := <-mainDone; err != nil {
		t.Fatal(err)
	}
	err = <-finished
	if mongo.IsDuplicateKeyError(err) {
		// A concurrent initial upsert on a brand-new fence can lose the insert.
		// It has not called the upstream: the same owned job can retry the read.
		err = reconcile()
	}
	if err != nil || !visible {
		t.Fatal("stale absence escaped the fence", err)
	}
	if ok, err := owner.Finish(ctx, lease); err != nil || !ok {
		t.Fatal("repair not confirmed", err)
	}
}

func TestUnacknowledgedLeasesExhaustBudgetAndBackoffIsBounded(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	cfg := Defaults()
	cfg.MaxAttempts = 2
	cfg.Backoff = 4 * time.Millisecond
	cfg.MaxBackoff = 9 * time.Millisecond
	s := New(mongoadapters.ForDatabase(db).Connection(), cfg)
	if err := s.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if s.delay(1) != 4*time.Millisecond || s.delay(2) != 8*time.Millisecond || s.delay(200) != 9*time.Millisecond {
		t.Fatal("unbounded retry delay")
	}
	if err := s.Enroll(ctx, 99); err != nil {
		t.Fatal(err)
	}
	c, ok, err := s.Claim(ctx)
	if err != nil || !ok {
		t.Fatal(err)
	}
	if err := s.Recheck(ctx, 99); err != nil {
		t.Fatal(err)
	}
	if owned, err := s.Owns(ctx, c); err != nil || owned {
		t.Fatal("old success may still acknowledge")
	}
	due(t, db, 99)
	c, ok, err = s.Claim(ctx)
	if err != nil || !ok || c.Attempts != 2 {
		t.Fatal("late external completion reset attempt budget", err)
	}
	due(t, db, 99)
	if _, ok, err = s.Claim(ctx); err != nil || ok {
		t.Fatal("unbounded redelivery after crash", err)
	}
	st, err := s.Stats(ctx)
	if err != nil || st.Manual != 1 {
		t.Fatal(st, err)
	}
}
