package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	_ "modernc.org/sqlite"
)

type fixedClock struct{ now time.Time }

func (c *fixedClock) Now() time.Time { return c.now }

func TestSQLiteAuditStorePersistQueryIdempotencyConflictAndRetention(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "audit.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	clk := &fixedClock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	conn := sqlconn.NewScoped("system.auditstore", "audit_sqlite", "sqlite", func() *sql.DB { return db })
	s := NewWithClock(Settings{Days: 7}, nil, nil, clk)
	ctx := context.Background()
	if err := s.OpenSQL(ctx, conn); err != nil {
		t.Fatalf("OpenSQL: %v", err)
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
		t.Fatalf("Store f1: %v", err)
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

	// Advance clock past retention window (7 days) and verify replay prunes expired rows.
	clk.now = clk.now.AddDate(0, 0, 8)
	if _, err := s.replay(ctx, ""); err != nil {
		t.Fatalf("replay prune: %v", err)
	}
	afterPrune, err := s.Query(ctx, audit.QueryFilter{})
	if err != nil || afterPrune.Total != 0 {
		t.Fatalf("Query after retention prune = (%+v, %v), want total=0", afterPrune, err)
	}
}
