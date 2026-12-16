package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func fact(n int) audit.Fact {
	return audit.Fact{
		ID:            fmt.Sprintf("%032x", n),
		CorrelationID: strings.Repeat("a", 32),
		Action:        "secrets.read",
		Actor:         audit.UUID("owner").String(),
		Outcome:       "succeeded",
		OccurredAt:    time.Now().UTC().Truncate(time.Millisecond),
	}
}

type unavailable struct{}

func (unavailable) put(context.Context, audit.Fact) error {
	return errors.New("synthetic secret error")
}

type fixedClock struct{ now time.Time }

func (c *fixedClock) Now() time.Time { return c.now }

func local(t *testing.T, cfg Settings, where destination, log *slog.Logger) *Store {
	t.Helper()
	j, err := openJournal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := New(cfg, log, nil)
	s.Enable()
	s.primary = where
	s.journal = j
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	startWriter(t, s)
	return s
}

func startWriter(t *testing.T, s *Store) {
	t.Helper()
	worker, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = s.RunJournal(worker) }()
	t.Cleanup(func() { stop(); <-done })
}

func TestDatastorePersistQueryIdempotencyConflictForeignTxAndRetention(t *testing.T) {
	clk := &fixedClock{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	ds := newMemStore("system.auditstore", "audit-mem", Schema())
	s := NewWithClock(Settings{Days: 7}, nil, nil, clk)
	ctx := context.Background()
	if err := s.Open(ctx, ds); err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	f1 := fact(1)
	f1.Action = "accounts.login"
	f1.OccurredAt = clk.now.Add(-2 * time.Minute)
	f2 := fact(2)
	f2.Action = "runtimeconfig.update"
	f2.OccurredAt = clk.now.Add(-1 * time.Minute)

	// Persist under a foreign extension transaction context: must detach cleanly.
	foreignCtx := transaction.WithOwner(ctx, "domains.accounts")
	if err := s.Store(foreignCtx, f1); err != nil {
		t.Fatalf("Store f1 under foreign tx: %v", err)
	}
	// Idempotent duplicate write succeeds.
	if err := s.Store(ctx, f1); err != nil {
		t.Fatalf("idempotent duplicate Store f1: %v", err)
	}
	// Conflicting payload with same ID fails unconfirmed.
	conflict := f1
	conflict.Outcome = "denied"
	if err := s.Store(ctx, conflict); !errors.Is(err, audit.ErrUnconfirmed) {
		t.Fatalf("conflicting Store err = %v, want audit.ErrUnconfirmed", err)
	}
	if err := s.Store(ctx, f2); err != nil {
		t.Fatalf("Store f2: %v", err)
	}

	// Query sorted descending by occurredAt and filter by action.
	page, err := s.Query(ctx, audit.QueryFilter{Page: 1, PageSize: 10})
	if err != nil || page.Total != 2 || len(page.Items) != 2 || page.Items[0].ID != f2.ID || page.Items[1].ID != f1.ID {
		t.Fatalf("Query all = (%+v, %v)", page, err)
	}
	filtered, err := s.Query(ctx, audit.QueryFilter{Action: "runtimeconfig.update"})
	if err != nil || filtered.Total != 1 || filtered.Items[0].ID != f2.ID {
		t.Fatalf("Query filtered = (%+v, %v)", filtered, err)
	}

	// Advance clock past retention window (7 days) and verify replay prunes expired records.
	clk.now = clk.now.AddDate(0, 0, 8)
	if _, err := s.replay(ctx, ""); err != nil {
		t.Fatalf("replay prune: %v", err)
	}
	afterPrune, err := s.Query(ctx, audit.QueryFilter{})
	if err != nil || afterPrune.Total != 0 {
		t.Fatalf("Query after retention prune = (%+v, %v), want total=0", afterPrune, err)
	}
}

func TestOpenUsesDefaultRetention180DaysWhenUnset(t *testing.T) {
	clk := &fixedClock{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	ds := newMemStore("system.auditstore", "audit-mem", Schema())
	s := NewWithClock(Settings{}, nil, nil, clk)
	ctx := context.Background()
	if err := s.Open(ctx, ds); err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	f := fact(9)
	f.OccurredAt = clk.now
	if err := s.Store(ctx, f); err != nil {
		t.Fatalf("Store: %v", err)
	}
	var saved eventDocument
	if err := ds.Collection(EventsCollection).FindOne(ctx, datastore.Eq("eventId", f.ID), datastore.FindOneOptions{}, &saved); err != nil {
		t.Fatalf("FindOne: %v", err)
	}
	wantExp := clk.now.Truncate(time.Millisecond).AddDate(0, 0, DefaultRetentionDays)
	if !saved.ExpiresAt.Equal(wantExp) {
		t.Fatalf("ExpiresAt = %v, want %v (default %d days)", saved.ExpiresAt, wantExp, DefaultRetentionDays)
	}
}

func TestJournalRecoveryAndReplayOverDatastore(t *testing.T) {
	ctx := t.Context()
	ds := newMemStore("system.auditstore", "audit-recovery", Schema())
	p, err := setupDatastore(ds, Settings{Days: 30}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Settings{
		Destination: "audit-recovery",
		Journal:     filepath.Join(privateDir(t), "retry.db"),
		Capacity:    2,
		Days:        30,
	}
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	s := local(t, cfg, unavailable{}, log)

	one, two, three := fact(1), fact(2), fact(3)
	one.OccurredAt = one.OccurredAt.AddDate(-1, 0, 0)
	for _, f := range []audit.Fact{one, one, two} {
		if err := s.Store(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Store(ctx, three); !errors.Is(err, audit.ErrUnconfirmed) {
		t.Fatal("full journal issued confirmation")
	}
	if err := s.Store(ctx, three); !errors.Is(err, audit.ErrUnconfirmed) {
		t.Fatal("second full journal issued confirmation")
	}
	if strings.Count(out.String(), "audit journal full") != 1 ||
		strings.Count(out.String(), "audit fact queued") != 1 ||
		strings.Contains(out.String(), "synthetic secret") ||
		strings.Contains(out.String(), one.ID) {
		t.Fatalf("unsafe or missing capacity transition alarm: %s", out.String())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s = local(t, cfg, p, log)
	batch, err := s.journal.batch("", 10)
	if err != nil || len(batch) != 2 || !batch[0].fact.OccurredAt.Equal(one.OccurredAt) {
		t.Fatal("restart lost pending fact")
	}
	// Confirm on the datastore primary but simulate losing the response before journal removal.
	if err := p.put(ctx, one); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s = local(t, cfg, p, log)
	if _, err := s.replay(ctx, ""); err != nil {
		t.Fatal(err)
	}
	rows, err := s.journal.batch("", 10)
	if err != nil || len(rows) != 0 {
		t.Fatal("acknowledged records remained pending")
	}
	if n, err := ds.Collection(EventsCollection).Count(ctx, datastore.All()); err != nil || n != 2 {
		t.Fatalf("replay duplicated or missed facts: count=%d err=%v", n, err)
	}
	var saved eventDocument
	if err := ds.Collection(EventsCollection).FindOne(ctx, datastore.Eq("eventId", one.ID), datastore.FindOneOptions{}, &saved); err != nil ||
		!saved.OccurredAt.Equal(one.OccurredAt) ||
		!saved.ExpiresAt.Equal(saved.ConfirmedAt.AddDate(0, 0, 30)) ||
		saved.ConfirmedAt.Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("retention shortened while pending: saved=%+v err=%v", saved, err)
	}

	conflict := one
	conflict.Outcome = "denied"
	if err := s.Store(ctx, conflict); !errors.Is(err, audit.ErrUnconfirmed) {
		t.Fatal("collision was acknowledged")
	}
	if err := s.Store(ctx, three); err != nil {
		t.Fatal(err)
	}
	if n, err := ds.Collection(EventsCollection).Count(ctx, datastore.All()); err != nil || n != 3 {
		t.Fatalf("recovery did not restore admission: count=%d err=%v", n, err)
	}
}

func TestOpenJournalSurvivesAuditRoleMigrationAcrossPhysicalStoreIDs(t *testing.T) {
	ctx := t.Context()
	journalPath := filepath.Join(privateDir(t), "audit.journal")

	// Simulate legacy journal bound to physical StoreID "audit_local" with a queued pending fact.
	legacyJournal, err := openJournal(Settings{
		Destination: "audit_local",
		Journal:     journalPath,
		Capacity:    16,
	})
	if err != nil {
		t.Fatalf("open legacy journal: %v", err)
	}
	queued := fact(42)
	if err := legacyJournal.add(queued); err != nil {
		t.Fatalf("queue fact in legacy journal: %v", err)
	}
	if err := legacyJournal.db.Close(); err != nil {
		t.Fatalf("close legacy journal: %v", err)
	}

	// Next boot after online migration of RoleAudit from "audit_local" to "audit_pg".
	migratedDS := newMemStore("system.auditstore", "audit_pg", Schema())
	s := New(Settings{Journal: journalPath, Days: 30}, nil, nil)
	if err := s.Open(ctx, migratedDS); err != nil {
		t.Fatalf("Open after RoleAudit migration (audit_local -> audit_pg) failed: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		_ = s.RunJournal(workerCtx)
	}()

	if _, err := s.replay(ctx, ""); err != nil {
		stopWorker()
		<-workerDone
		t.Fatalf("replay queued journal fact into migrated audit_pg: %v", err)
	}
	if n, err := migratedDS.Collection(EventsCollection).Count(ctx, datastore.All()); err != nil || n != 1 {
		stopWorker()
		<-workerDone
		t.Fatalf("expected queued fact replayed into audit_pg, got count=%d err=%v", n, err)
	}

	// Subsequent restart against a third store ID ("audit_cluster_pg") also succeeds cleanly.
	stopWorker()
	<-workerDone
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	clusterDS := newMemStore("system.auditstore", "audit_cluster_pg", Schema())
	s2 := New(Settings{Journal: journalPath, Days: 30}, nil, nil)
	if err := s2.Open(ctx, clusterDS); err != nil {
		t.Fatalf("Open on audit_cluster_pg failed: %v", err)
	}
	t.Cleanup(func() { _ = s2.Close() })
}

type testArchiveObjects struct {
	mu      sync.Mutex
	failPut error
	blobs   map[string][]byte
}

func newTestArchiveObjects() *testArchiveObjects {
	return &testArchiveObjects{blobs: map[string][]byte{}}
}

func (o *testArchiveObjects) DriverName() string { return "test-archive" }

func (o *testArchiveObjects) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	o.mu.Lock()
	fail := o.failPut
	o.mu.Unlock()
	if fail != nil {
		return objectstore.ObjectInfo{}, fail
	}
	raw, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	o.mu.Lock()
	o.blobs[in.Key] = raw
	o.mu.Unlock()
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(raw)), ContentType: in.ContentType}, nil
}

func (o *testArchiveObjects) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	o.mu.Lock()
	raw, ok := o.blobs[in.Key]
	o.mu.Unlock()
	if !ok {
		return objectstore.GetOutput{}, objectstore.ErrNotFound
	}
	cp := slices.Clone(raw)
	return objectstore.GetOutput{Body: io.NopCloser(bytes.NewReader(cp)), Info: objectstore.ObjectInfo{Key: in.Key, Size: int64(len(cp))}}, nil
}

func (o *testArchiveObjects) HeadObject(_ context.Context, key string) (objectstore.ObjectInfo, error) {
	o.mu.Lock()
	raw, ok := o.blobs[key]
	o.mu.Unlock()
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	return objectstore.ObjectInfo{Key: key, Size: int64(len(raw))}, nil
}

func (o *testArchiveObjects) DeleteObject(_ context.Context, key string) error {
	o.mu.Lock()
	delete(o.blobs, key)
	o.mu.Unlock()
	return nil
}

func (o *testArchiveObjects) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (o *testArchiveObjects) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, objectstore.ErrUnavailable
}
func (o *testArchiveObjects) PresignGet(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, objectstore.ErrUnavailable
}
func (o *testArchiveObjects) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, objectstore.ErrUnavailable
}
func (o *testArchiveObjects) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, objectstore.ErrUnavailable
}
func (o *testArchiveObjects) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, objectstore.ErrUnavailable
}
func (o *testArchiveObjects) AbortMultipart(context.Context, string, string) error {
	return objectstore.ErrUnavailable
}

func TestColdArchiverOnRealSQLiteArchivesExpiredEventsBeforeDeleting(t *testing.T) {
	ctx := t.Context()
	sqliteDS := datastoretest.NewStore(t, "system.auditstore", Schema())
	archiverObjs := newTestArchiveObjects()

	wallNow := time.Now().UTC().Truncate(time.Millisecond)
	clk := &fixedClock{now: wallNow.Add(-72 * time.Hour)}

	s := NewWithClock(Settings{Days: 1}, nil, nil, clk).WithArchiver(archiverObjs, func() quota.AsyncPolicy {
		return quota.AsyncPolicy{
			AuditHotRetentionDays:   1,
			AuditColdArchiveEnabled: true,
		}
	})
	if err := s.Open(ctx, sqliteDS); err != nil {
		t.Fatalf("Open on SQLite datastore: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	// 1. Insert an audit fact whose ExpiresAt is 48 hours in the past relative to real wall-clock NOW().
	expiredFact := fact(101)
	expiredFact.Action = "rbac.revoke"
	expiredFact.OccurredAt = clk.now
	if err := s.Store(ctx, expiredFact); err != nil {
		t.Fatalf("Store expiredFact: %v", err)
	}

	// 2. Advance clock to real wallNow and insert a fresh active audit fact;
	// SQLite driver must NOT silently hard-delete expiredFact before cold archiving!
	clk.now = wallNow
	freshFact := fact(102)
	freshFact.Action = "accounts.login"
	freshFact.OccurredAt = wallNow
	if err := s.Store(ctx, freshFact); err != nil {
		t.Fatalf("Store freshFact: %v", err)
	}

	// 3. Negative control: if object storage upload fails, hot SQLite row must NOT be deleted.
	archiverObjs.failPut = errors.New("object storage temporarily unreachable")
	if _, err := s.replay(ctx, ""); err != nil {
		t.Fatalf("replay during simulated object store outage: %v", err)
	}
	if count, err := sqliteDS.Collection(EventsCollection).Count(ctx, datastore.All()); err != nil || count != 2 {
		t.Fatalf("expected both events retained in SQLite while object store upload fails, got count=%d err=%v", count, err)
	}

	// 4. Restore object storage availability and run replay -> must archive expiredFact to .jsonl.zst and THEN delete it!
	archiverObjs.failPut = nil
	if _, err := s.replay(ctx, ""); err != nil {
		t.Fatalf("replay archive sweep: %v", err)
	}

	archiverObjs.mu.Lock()
	keys := slices.Sorted(maps.Keys(archiverObjs.blobs))
	archiverObjs.mu.Unlock()
	if len(keys) != 1 || !strings.HasPrefix(keys[0], "audit-archives/") || !strings.HasSuffix(keys[0], ".jsonl.zst") {
		t.Fatalf("expected 1 .jsonl.zst cold archive uploaded to object storage, got keys=%v", keys)
	}

	// Decompress and verify the archived JSONL payload matches expiredFact.
	zr, err := zstd.NewReader(bytes.NewReader(archiverObjs.blobs[keys[0]]))
	if err != nil {
		t.Fatalf("zstd.NewReader: %v", err)
	}
	decompressed, err := io.ReadAll(zr)
	zr.Close()
	if err != nil {
		t.Fatalf("decompress .jsonl.zst archive: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(decompressed)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 archived JSONL event, got %d (%s)", len(lines), string(decompressed))
	}
	var archivedDoc eventDocument
	if err := json.Unmarshal([]byte(lines[0]), &archivedDoc); err != nil {
		t.Fatalf("unmarshal archived JSONL line: %v", err)
	}
	if archivedDoc.EventID != expiredFact.ID || archivedDoc.Action != "rbac.revoke" {
		t.Fatalf("unexpected archived event document: %+v", archivedDoc)
	}

	// Verify expiredFact was deleted from hot SQLite table AFTER durable upload while freshFact remains queryable!
	page, err := s.Query(ctx, audit.QueryFilter{})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != freshFact.ID {
		t.Fatalf("expected only freshFact remaining in hot SQLite table after cold archive purge, got page=%+v err=%v", page, err)
	}
}
