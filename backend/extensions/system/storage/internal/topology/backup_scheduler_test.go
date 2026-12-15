package topology_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

type manualClock struct {
	mu  sync.Mutex
	now time.Time
}

func newManualClock(t time.Time) *manualClock {
	return &manualClock{now: t.UTC()}
}

func (c *manualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *manualClock) Set(t time.Time) {
	c.mu.Lock()
	c.now = t.UTC()
	c.mu.Unlock()
}

func TestCronScheduleParsingAndMatching(t *testing.T) {
	daily3, err := topology.ParseCronSchedule("0 3 * * *")
	if err != nil {
		t.Fatalf("ParseCronSchedule 0 3 * * *: %v", err)
	}
	if ok, _ := daily3.Matches(time.Date(2026, 12, 15, 2, 59, 0, 0, time.UTC)); ok {
		t.Fatal("expected 02:59 UTC not to match 0 3 * * *")
	}
	if ok, slot := daily3.Matches(time.Date(2026, 12, 15, 3, 0, 42, 0, time.UTC)); !ok || slot <= 0 {
		t.Fatalf("expected 03:00:42 UTC to match 0 3 * * *, got ok=%v slot=%d", ok, slot)
	}

	hourly, err := topology.ParseCronSchedule("@hourly")
	if err != nil {
		t.Fatalf("ParseCronSchedule @hourly: %v", err)
	}
	if ok, _ := hourly.Matches(time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC)); !ok {
		t.Fatal("expected 14:00 UTC to match @hourly")
	}
	if ok, _ := hourly.Matches(time.Date(2026, 12, 15, 14, 15, 0, 0, time.UTC)); ok {
		t.Fatal("expected 14:15 UTC not to match @hourly")
	}

	dailyMacro, err := topology.ParseCronSchedule("@daily")
	if err != nil {
		t.Fatalf("ParseCronSchedule @daily: %v", err)
	}
	if ok, _ := dailyMacro.Matches(time.Date(2026, 12, 15, 0, 0, 5, 0, time.UTC)); !ok {
		t.Fatal("expected 00:00 UTC to match @daily")
	}

	for _, bad := range []string{"", "0 3 *", "99 3 * * *", "0 25 * * *", "@every 5s", "not-a-cron"} {
		if _, err := topology.ParseCronSchedule(bad); err == nil {
			t.Fatalf("expected ParseCronSchedule(%q) to fail", bad)
		}
	}
}

func TestScheduledBackupsClusterCASMutualExclusionRetentionAndShutdown(t *testing.T) {
	admin := newFakeControlAdmin()
	clk := newManualClock(time.Date(2026, 12, 15, 2, 59, 0, 0, time.UTC))

	dirA := t.TempDir()
	dirB := t.TempDir()
	routerA := topology.NewDynamicRouterWithDataDir(baseSingleNodeTopology(), dirA)
	routerB := topology.NewDynamicRouterWithDataDir(baseSingleNodeTopology(), dirB)

	mgrA, err := topology.NewManager(topology.ManagerOptions{
		Router:            routerA,
		Mutator:           routerA,
		Admin:             admin,
		Clock:             clk,
		SchedulerInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewManager A: %v", err)
	}
	mgrB, err := topology.NewManager(topology.ManagerOptions{
		Router:            routerB,
		Mutator:           routerB,
		Admin:             admin,
		Clock:             clk,
		SchedulerInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewManager B: %v", err)
	}

	// Reject malformed cron expressions on UpdateBackupPolicy.
	if _, err := mgrA.UpdateBackupPolicy(t.Context(), storageport.BackupPolicy{
		Enabled:      true,
		CronSchedule: "invalid cron",
		RetainCount:  2,
	}, "admin-1", "bad cron"); !errors.Is(err, storageport.ErrInvalidStorageState) {
		t.Fatalf("expected ErrInvalidStorageState on invalid cronSchedule, got %v", err)
	}

	if _, err := mgrA.UpdateBackupPolicy(t.Context(), storageport.BackupPolicy{
		Enabled:           true,
		CronSchedule:      "0 3 * * *",
		IncludeBlobs:      false,
		VerifyAfterBackup: false,
		RetainCount:       2,
		PreUpdateHook:     true,
	}, "admin-1", "enable nightly backup"); err != nil {
		t.Fatalf("UpdateBackupPolicy: %v", err)
	}

	// 02:59 UTC -> neither replica triggers.
	if ran, _, err := mgrA.EvalBackupTick(t.Context()); err != nil || ran {
		t.Fatalf("expected no scheduled backup at 02:59, got ran=%v err=%v", ran, err)
	}

	// 03:00 UTC -> race two replicas concurrently; CAS fence must ensure exactly 1 replica executes.
	clk.Set(time.Date(2026, 12, 15, 3, 0, 10, 0, time.UTC))
	var wins atomic.Int32
	var wg sync.WaitGroup
	for _, m := range []*topology.Manager{mgrA, mgrB} {
		wg.Add(1)
		go func(mgr *topology.Manager) {
			defer wg.Done()
			ran, rec, err := mgr.EvalBackupTick(t.Context())
			if err != nil {
				t.Errorf("EvalBackupTick error: %v", err)
				return
			}
			if ran {
				if rec.Trigger != "auto_scheduled" || rec.State != "completed" {
					t.Errorf("unexpected scheduled backup record: %+v", rec)
				}
				wins.Add(1)
			}
		}(m)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("expected exactly 1 replica to win scheduled backup CAS fence, got %d", wins.Load())
	}
	// Second tick within same 03:00 UTC minute must be a no-op on both replicas.
	if ran, _, err := mgrA.EvalBackupTick(t.Context()); err != nil || ran {
		t.Fatalf("expected duplicate tick in same minute to skip, got ran=%v err=%v", ran, err)
	}

	// Verify retention pruning on mgrA: create 1 manual backup + 3 daily auto_scheduled backups with RetainCount=2.
	manualRec, err := mgrA.CreateBackup(t.Context(), storageport.BackupRequest{
		Label:   "pinned-manual",
		Trigger: "manual",
	}, "admin-1")
	if err != nil {
		t.Fatalf("CreateBackup manual: %v", err)
	}

	for dayOffset := 1; dayOffset <= 3; dayOffset++ {
		clk.Set(time.Date(2026, 12, 15+dayOffset, 3, 0, 0, 0, time.UTC))
		ran, _, err := mgrA.EvalBackupTick(t.Context())
		if err != nil || !ran {
			t.Fatalf("day +%d expected scheduled backup to run, got ran=%v err=%v", dayOffset, ran, err)
		}
	}

	backups, err := mgrA.ListBackups(t.Context(), 0)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	scheduledCount := 0
	foundManual := false
	for _, b := range backups {
		if b.ID == manualRec.ID {
			foundManual = true
		}
		if b.Trigger == "auto_scheduled" {
			scheduledCount++
		}
	}
	if !foundManual {
		t.Fatalf("expected manual backup %q to be preserved across scheduled pruning, got %+v", manualRec.ID, backups)
	}
	if scheduledCount != 2 {
		t.Fatalf("expected RetainCount=2 auto_scheduled backups after pruning, got %d (%+v)", scheduledCount, backups)
	}

	// Verify supervised RunBackupScheduler exits cleanly when context is canceled.
	runCtx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- mgrA.RunBackupScheduler(runCtx)
	}()
	time.Sleep(25 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunBackupScheduler returned unexpected error on shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RunBackupScheduler did not exit promptly on context cancellation")
	}
}
