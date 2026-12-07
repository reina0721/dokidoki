package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs/internal/store"
	_ "modernc.org/sqlite"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func openSQLiteJobsStore(t *testing.T, clk *fakeClock) (*store.SQLStore, *sql.DB) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "jobs.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	for _, pragma := range []string{"PRAGMA journal_mode=WAL;", "PRAGMA busy_timeout=5000;"} {
		if _, err := db.Exec(pragma); err != nil {
			t.Fatalf("pragma %s: %v", pragma, err)
		}
	}
	conn := sqlconn.NewScoped("system.jobs", "jobs_sqlite", "sqlite", func() *sql.DB { return db })
	s := store.NewSQL(conn, clk)
	if err := s.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	// Verify idempotent re-run.
	if err := s.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema second call: %v", err)
	}
	return s, db
}

func TestSQLiteJobQueueLifecycleFencingSchedulesAndIsolation(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	s, _ := openSQLiteJobsStore(t, clk)
	ctx := context.Background()

	// 1. Foreign extension transaction context MUST be detached automatically.
	foreignCtx := transaction.WithOwner(ctx, "domains.accounts")
	id1, err := s.Enqueue(foreignCtx, jobs.Request{
		Queue:       jobs.QueueGeneral,
		Kind:        "email.send",
		DedupeKey:   "mail:1",
		Payload:     []byte(`{"to":"a@example.com"}`),
		Priority:    10,
		MaxAttempts: 2,
	})
	if err != nil || id1 == "" {
		t.Fatalf("Enqueue under foreign tx ctx: id=%q err=%v", id1, err)
	}

	// 2. Duplicate dedupe key rejected & EnqueueIdempotent returns existing ID.
	if _, err := s.Enqueue(ctx, jobs.Request{Queue: jobs.QueueGeneral, Kind: "email.send", DedupeKey: "mail:1"}); !errors.Is(err, jobs.ErrDuplicateJob) {
		t.Fatalf("duplicate enqueue err = %v, want ErrDuplicateJob", err)
	}
	gotID, created, err := s.EnqueueIdempotent(ctx, jobs.Request{Queue: jobs.QueueGeneral, Kind: "email.send", DedupeKey: "mail:1"})
	if err != nil || created || gotID != id1 {
		t.Fatalf("EnqueueIdempotent = (%q, %v, %v), want (%q, false, nil)", gotID, created, err, id1)
	}

	// 3. Lower priority job and future job.
	idLow, err := s.Enqueue(ctx, jobs.Request{Queue: jobs.QueueGeneral, Kind: "email.send", Priority: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enqueue(ctx, jobs.Request{Queue: jobs.QueueGeneral, Kind: "email.send", Priority: 99, RunAt: clk.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	// 4. Priority ordering + concurrent claim safety.
	c1, ok, err := s.Claim(ctx, jobs.QueueGeneral, 30*time.Second, nil)
	if err != nil || !ok || c1.JobID != id1 || c1.Attempt != 1 {
		t.Fatalf("Claim 1 = (%+v, %v, %v), want %q attempt 1", c1, ok, err, id1)
	}

	var wins atomic.Int32
	var winner atomic.Value
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			c, claimed, cerr := s.Claim(ctx, jobs.QueueGeneral, 30*time.Second, nil)
			if cerr != nil {
				t.Errorf("concurrent claim err: %v", cerr)
				return
			}
			if claimed {
				wins.Add(1)
				winner.Store(c.JobID)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 || winner.Load() != idLow {
		t.Fatalf("concurrent claim wins=%d winner=%v, want 1 and %q", wins.Load(), winner.Load(), idLow)
	}

	// 5. Heartbeat extend & progress tracking.
	if ok, err := s.ExtendLease(ctx, c1.JobID, c1.LeaseToken, 10*time.Second, 45, "rendering"); err != nil || !ok {
		t.Fatalf("ExtendLease = (%v, %v), want (true, nil)", ok, err)
	}
	rec, found, err := s.GetStatus(ctx, c1.JobID)
	if err != nil || !found || rec.ProgressPct != 45 || rec.Stage != "rendering" {
		t.Fatalf("GetStatus after ExtendLease = (%+v, %v, %v)", rec, found, err)
	}

	// 6. Lease expiry takeover & stale fencing.
	clk.Advance(15 * time.Second)
	c2, ok, err := s.Claim(ctx, jobs.QueueGeneral, 10*time.Second, nil)
	if err != nil || !ok || c2.JobID != id1 || c2.Attempt != 2 || c2.LeaseToken == c1.LeaseToken {
		t.Fatalf("Takeover claim = (%+v, %v, %v)", c2, ok, err)
	}
	if ok, err := s.Complete(ctx, c1.JobID, c1.LeaseToken); err != nil || ok {
		t.Fatalf("stale Complete must be fenced: (%v, %v)", ok, err)
	}

	// 7. Fail at maxAttempts transitions to manual dead-letter and frees dedupeKey.
	if ok, err := s.Fail(ctx, c2.JobID, c2.LeaseToken, "boom", time.Second, 2); err != nil || !ok {
		t.Fatalf("Fail = (%v, %v)", ok, err)
	}
	rec, found, err = s.GetStatus(ctx, id1)
	if err != nil || !found || rec.State != jobs.StateManual || rec.LastError != "boom" {
		t.Fatalf("status after maxAttempts fail = (%+v, %v, %v)", rec, found, err)
	}
	if _, err := s.Enqueue(ctx, jobs.Request{Queue: jobs.QueueGeneral, Kind: "email.send", DedupeKey: "mail:1"}); err != nil {
		t.Fatalf("re-enqueue after manual dead-letter failed: %v", err)
	}

	// 8. CancelByDedupe cancels active job and frees dedupeKey.
	if err := s.CancelByDedupe(ctx, "mail:1"); err != nil {
		t.Fatalf("CancelByDedupe: %v", err)
	}
	if _, err := s.Enqueue(ctx, jobs.Request{Queue: jobs.QueueGeneral, Kind: "email.send", DedupeKey: "mail:1"}); err != nil {
		t.Fatalf("re-enqueue after cancel failed: %v", err)
	}

	// 9. ReleaseLease returns job to pending without burning attempt budget.
	cRel, ok, err := s.Claim(ctx, jobs.QueueGeneral, 10*time.Second, nil)
	if err != nil || !ok || cRel.Attempt != 1 {
		t.Fatalf("claim for release: (%+v, %v, %v)", cRel, ok, err)
	}
	if ok, err := s.ReleaseLease(ctx, cRel.JobID, cRel.LeaseToken); err != nil || !ok {
		t.Fatalf("ReleaseLease: (%v, %v)", ok, err)
	}
	cRel2, ok, err := s.Claim(ctx, jobs.QueueGeneral, 10*time.Second, nil)
	if err != nil || !ok || cRel2.JobID != cRel.JobID || cRel2.Attempt != 1 {
		t.Fatalf("re-claim after release: (%+v, %v, %v)", cRel2, ok, err)
	}
	if ok, err := s.Complete(ctx, cRel2.JobID, cRel2.LeaseToken); err != nil || !ok {
		t.Fatalf("Complete: (%v, %v)", ok, err)
	}

	// 10. Recurring schedule triggers once per window and deduplicates while active.
	spec := jobs.ScheduleSpec{ID: "cleanup.nightly", Queue: jobs.QueueHeavy, Kind: "cleanup.run", Interval: time.Minute}
	schedJobID, triggered, err := s.EnsureScheduleDue(ctx, spec, clk.Now())
	if err != nil || !triggered || schedJobID == "" {
		t.Fatalf("first EnsureScheduleDue = (%q, %v, %v)", schedJobID, triggered, err)
	}
	if _, triggeredAgain, err := s.EnsureScheduleDue(ctx, spec, clk.Now().Add(10*time.Second)); err != nil || triggeredAgain {
		t.Fatalf("early EnsureScheduleDue = (%v, %v), want (false, nil)", triggeredAgain, err)
	}
	// Advance past interval while previous scheduled job is still pending -> deduped!
	clk.Advance(2 * time.Minute)
	if _, triggeredDup, err := s.EnsureScheduleDue(ctx, spec, clk.Now()); err != nil || triggeredDup {
		t.Fatalf("active-dedupe EnsureScheduleDue = (%v, %v), want (false, nil)", triggeredDup, err)
	}
	// Claim and complete first scheduled job, then next due tick succeeds.
	sc, ok, err := s.Claim(ctx, jobs.QueueHeavy, 10*time.Second, nil)
	if err != nil || !ok || sc.JobID != schedJobID {
		t.Fatalf("claim scheduled job: (%+v, %v, %v)", sc, ok, err)
	}
	if ok, err := s.Complete(ctx, sc.JobID, sc.LeaseToken); err != nil || !ok {
		t.Fatalf("complete scheduled job: (%v, %v)", ok, err)
	}
	clk.Advance(2 * time.Minute)
	schedJobID2, triggered2, err := s.EnsureScheduleDue(ctx, spec, clk.Now())
	if err != nil || !triggered2 || schedJobID2 == "" || schedJobID2 == schedJobID {
		t.Fatalf("second EnsureScheduleDue = (%q, %v, %v)", schedJobID2, triggered2, err)
	}
}
