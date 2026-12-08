package indexrepair

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestStoragePreparationRequiresReachableStore(t *testing.T) {
	ctx := context.Background()
	if err := New(nil, Defaults()).PrepareStorage(ctx); !errors.Is(err, errUnavailable) {
		t.Fatalf("expected errUnavailable for nil store, got %v", err)
	}
	ds := datastoretest.NewStore(t, "domains.videos")
	ledger := New(ds, Defaults())
	if err := ledger.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Enroll(ctx, 1); err != nil {
		t.Fatal(err)
	}
	c, ok, err := ledger.Claim(ctx)
	if err != nil || !ok {
		t.Fatal("missing claim", err)
	}
	if ok, err := ledger.Finish(ctx, c); err != nil || !ok {
		t.Fatal(err)
	}
}

func TestManualPageIsOrderedBoundedAndSafeOnHistoricalReason(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.videos")
	s := New(ds, Defaults())
	rows := make([]any, 0, 40)
	for i := 40; i > 0; i-- {
		reason := "expired"
		if i%2 == 0 {
			reason = "fixture-private-value"
		}
		rows = append(rows, datastore.Document{"_id": int64(i), "state": "manual", "attempts": 8, "reason": reason, "unrelated": "private"})
	}
	if err := ds.Collection(WorkCollection).InsertMany(ctx, rows, true); err != nil {
		t.Fatal(err)
	}
	first, err := s.Manual(ctx, 0)
	if err != nil || len(first) != 33 || first[0].ID != 1 || first[32].ID != 33 || first[0].Reason != "expired" || first[1].Reason != "unknown" {
		t.Fatal("invalid operator page", first, err)
	}
	rest, err := s.Manual(ctx, first[31].ID)
	if err != nil || len(rest) != 8 || rest[0].ID != 33 || rest[7].ID != 40 {
		t.Fatal("invalid continuation", rest, err)
	}
	if _, err = s.Manual(ctx, -1); !errors.Is(err, errID) {
		t.Fatal("negative paging cursor accepted")
	}
}
