//go:build postgres

package driver

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

func TestSequenceScanner(t *testing.T) {
	b, _, _ := windowStore(t)
	ctx := t.Context()
	owner := "owner-" + datastore.NewID()
	other := owner + "-other"
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := b.pool.Exec(ctx, "DELETE FROM "+QuoteIdent(metaSequencesTable)+" WHERE owner IN ($1,$2)", owner, other); err != nil {
			t.Error(err)
		}
	})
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
