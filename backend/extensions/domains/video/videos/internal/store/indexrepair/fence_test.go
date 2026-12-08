package indexrepair

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestMissingVideoWorkerWaitsForTransactionOutcomeBeforeExternalEffect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos", datastore.SchemaSpec{
		ID: "test-indexrepair-fence",
		Collections: []datastore.CollectionSpec{
			{Name: "videos"},
			{Name: WorkCollection},
			{Name: fenceCollection},
		},
	})
	owner := New(ds, Defaults())
	if err := owner.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	const id = int64(32)
	marked := make(chan struct{})
	release := make(chan struct{})
	var proceed sync.Once
	defer proceed.Do(func() { close(release) })

	if ds.ActiveDriver() == "sqlite" {
		if _, err := owner.Intent(ctx, id); err != nil {
			t.Fatal(err)
		}
		due(t, ds, id)
		lease, ok, err := owner.Claim(ctx)
		if err != nil || !ok {
			t.Fatal("missing claim", err)
		}
		mainDone := make(chan error, 1)
		go func() {
			mainDone <- ds.WithinTx(ctx, func(tx context.Context) error {
				if err := ds.Collection("videos").InsertOne(tx, datastore.Document{"_id": id, "pendingReview": false}); err != nil {
					return err
				}
				if err := owner.Fence(tx, id); err != nil {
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
		var visible bool
		finished := make(chan error, 1)
		go func() {
			finished <- ds.WithinTx(ctx, func(tx context.Context) error {
				var row datastore.Document
				err := ds.Collection("videos").FindOne(tx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &row)
				missing := errors.Is(err, datastore.ErrNotFound)
				if err != nil && !missing {
					return err
				}
				if err := owner.Fence(tx, id); err != nil {
					return err
				}
				ok, err := owner.Owns(tx, lease)
				if err != nil || !ok {
					return errors.New("lost test lease")
				}
				visible = !missing
				return nil
			})
		}()
		select {
		case err := <-finished:
			t.Fatal("worker acted before main transaction committed", err)
		case <-time.After(30 * time.Millisecond):
		}
		proceed.Do(func() { close(release) })
		if err := <-mainDone; err != nil {
			t.Fatal(err)
		}
		if err := <-finished; err != nil || !visible {
			t.Fatal("stale absence escaped the fence", err)
		}
		if ok, err := owner.Finish(ctx, lease); err != nil || !ok {
			t.Fatal("repair not confirmed", err)
		}
		return
	}

	mainDone := make(chan error, 1)
	go func() {
		mainDone <- ds.WithinTx(ctx, func(tx context.Context) error {
			if err := ds.Collection("videos").InsertOne(tx, datastore.Document{"_id": id, "pendingReview": false}); err != nil {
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
	due(t, ds, id)
	lease, ok, err := owner.Claim(ctx)
	if err != nil || !ok {
		t.Fatal("missing claim", err)
	}
	firstRead := make(chan struct{})
	var sawOld sync.Once
	var visible bool
	reconcile := func() error {
		return ds.WithinTx(ctx, func(tx context.Context) error {
			var row datastore.Document
			err := ds.Collection("videos").FindOne(tx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &row)
			missing := errors.Is(err, datastore.ErrNotFound)
			if err != nil && !missing {
				return err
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
	if errors.Is(err, datastore.ErrDuplicateKey) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	cfg := Defaults()
	cfg.MaxAttempts = 2
	cfg.Backoff = 4 * time.Millisecond
	cfg.MaxBackoff = 9 * time.Millisecond
	s := New(ds, cfg)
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
	due(t, ds, 99)
	c, ok, err = s.Claim(ctx)
	if err != nil || !ok || c.Attempts != 2 {
		t.Fatal("late external completion reset attempt budget", err)
	}
	due(t, ds, 99)
	if _, ok, err = s.Claim(ctx); err != nil || ok {
		t.Fatal("unbounded redelivery after crash", err)
	}
	st, err := s.Stats(ctx)
	if err != nil || st.Manual != 1 {
		t.Fatal(st, err)
	}
}
