package store

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestDataExportStoreMongoLifecycleAndIndexes(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()

	if err := Preparation().Ensure(ctx, conn); err != nil {
		t.Fatalf("Preparation.Ensure: %v", err)
	}

	st := New(conn, nil)
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	// Failed export does NOT block cooldown.
	failed := api.ExportRecord{
		ExportID:            "exp-failed-0001",
		AccountID:           "acc-1",
		Status:              api.StatusFailed,
		ArchivePasswordHint: "Ab****************Yz",
		RequestedAt:         base.UnixMilli(),
		ErrorCode:           "source_export_failed",
	}
	if err := st.Create(ctx, failed); err != nil {
		t.Fatalf("Create failed export: %v", err)
	}
	if _, blocking, err := st.FindBlockingExport(ctx, "acc-1", base.Add(-24*time.Hour).UnixMilli()); err != nil || blocking {
		t.Fatalf("failed export should not block cooldown: blocking=%v err=%v", blocking, err)
	}

	// Queued export DOES block cooldown.
	queued := api.ExportRecord{
		ExportID:            "exp-queued-0002",
		AccountID:           "acc-1",
		Status:              api.StatusQueued,
		ArchivePasswordHint: "Cd****************Wx",
		RequestedAt:         base.Add(time.Minute).UnixMilli(),
	}
	if err := st.Create(ctx, queued); err != nil {
		t.Fatalf("Create queued export: %v", err)
	}
	if blk, blocking, err := st.FindBlockingExport(ctx, "acc-1", base.Add(-24*time.Hour).UnixMilli()); err != nil || !blocking || blk.ExportID != queued.ExportID {
		t.Fatalf("expected queued export to block cooldown: %+v blocking=%v err=%v", blk, blocking, err)
	}

	// Transition queued -> processing -> ready -> expired.
	ok, err := st.MarkProcessing(ctx, queued.ExportID)
	if err != nil || !ok {
		t.Fatalf("MarkProcessing: ok=%v err=%v", ok, err)
	}
	readyAt := base.Add(2 * time.Minute).UnixMilli()
	expiresAt := base.Add(7*24*time.Hour + 2*time.Minute).UnixMilli()
	if err := st.MarkReady(ctx, queued.ExportID, "data-exports/acc-1/exp-queued-0002.zip", 1024, readyAt, expiresAt); err != nil {
		t.Fatalf("MarkReady: %v", err)
	}
	// Already ready cannot re-enter processing.
	if ok, err := st.MarkProcessing(ctx, queued.ExportID); err != nil || ok {
		t.Fatalf("ready export must not re-enter processing: ok=%v err=%v", ok, err)
	}

	// Listing returns newest first.
	list, err := st.ListByAccount(ctx, "acc-1", 0, 10)
	if err != nil || list.Total != 2 || len(list.Items) != 2 || list.Items[0].ExportID != queued.ExportID {
		t.Fatalf("ListByAccount: %+v err=%v", list, err)
	}

	// Before expiry: ListExpiredReady returns none; after expiry: returns ready record.
	expiredBefore, err := st.ListExpiredReady(ctx, expiresAt-1, 10)
	if err != nil || len(expiredBefore) != 0 {
		t.Fatalf("expected 0 expired before TTL, got %+v err=%v", expiredBefore, err)
	}
	expiredAfter, err := st.ListExpiredReady(ctx, expiresAt, 10)
	if err != nil || len(expiredAfter) != 1 || expiredAfter[0].ExportID != queued.ExportID {
		t.Fatalf("expected 1 expired at TTL, got %+v err=%v", expiredAfter, err)
	}
	if err := st.MarkExpired(ctx, queued.ExportID); err != nil {
		t.Fatalf("MarkExpired: %v", err)
	}
	got, found, err := st.FindByID(ctx, queued.ExportID)
	if err != nil || !found || got.Status != api.StatusExpired || got.ObjectKey != "" {
		t.Fatalf("after MarkExpired: %+v found=%v err=%v", got, found, err)
	}
}
