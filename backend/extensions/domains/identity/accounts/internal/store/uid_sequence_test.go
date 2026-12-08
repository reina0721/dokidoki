package store

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestUIDAllocatorsShareOneCounterInTheirTransactions(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.accounts", Schema())
	stores := []*Store{New(ds), New(ds)}
	rollback := errors.New("undo")
	if err := ds.Collection("user-auths").InsertOne(ctx, map[string]any{"UUID": "seed-900", "uid": int64(900), "email": "seed900@example.test", "emailLowerCase": "seed900@example.test"}); err != nil {
		t.Fatal(err)
	}
	for i, s := range stores {
		if _, err := s.NextUID(ctx); err == nil {
			t.Fatal("UID allocation escaped transaction")
		}
		if err := ds.WithinTx(ctx, func(tx context.Context) error {
			n, err := s.NextUID(tx)
			if err != nil {
				return err
			}
			if n != int64(i+1) {
				t.Fatalf("UID %d, want %d", n, i+1)
			}
			return rollback
		}); !errors.Is(err, rollback) {
			t.Fatal(err)
		}
		if err := ds.WithinTx(ctx, func(tx context.Context) error {
			n, err := s.NextUID(tx)
			if err == nil && n != int64(i+1) {
				t.Fatalf("rolled-back number not reused: %d", n)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	// The v1 UID sequence is int64. The video's lower browser ceiling belongs
	// to the video owner and must not be applied to UID allocation.
	const last int64 = 1<<53 - 1
	if _, err := ds.EnsureSequenceAtLeast(ctx, "user", last); err != nil {
		t.Fatal(err)
	}
	if err := ds.WithinTx(ctx, func(tx context.Context) error {
		canceled, stop := context.WithCancel(tx)
		stop()
		_, err := stores[0].NextUID(canceled)
		return err
	}); !errors.Is(err, context.Canceled) {
		t.Fatal("allocation lost the caller's cancellation", err)
	}
	if err := ds.WithinTx(ctx, func(tx context.Context) error {
		n, err := stores[1].NextUID(tx)
		if err == nil && n != last+1 {
			t.Fatalf("large UID = %d", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
