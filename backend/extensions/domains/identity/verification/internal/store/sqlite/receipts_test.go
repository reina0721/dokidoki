package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	_ "modernc.org/sqlite"
)

type testDB struct {
	*sql.DB
	transaction.Owner
	unknown bool
	begins  int
}
type txKey struct{}

func (h *testDB) Runner(ctx context.Context) (Runner, error) {
	view, err := h.View(ctx)
	if err != nil {
		return nil, err
	}
	if view == transaction.Active {
		return ctx.Value(txKey{}).(*sql.Tx), nil
	}
	return h.DB, nil
}
func (h *testDB) RequireJoined(ctx context.Context) error {
	v, e := h.View(ctx)
	if e != nil {
		return e
	}
	if v != transaction.Active {
		return transaction.ErrNotJoined
	}
	return nil
}
func (h *testDB) OwnCommit(ctx context.Context, fn func(context.Context) error) error {
	v, e := h.View(ctx)
	if e != nil {
		return e
	}
	if v == transaction.Active {
		return transaction.ErrAlreadyJoined
	}
	return h.Within(ctx, fn)
}
func (h *testDB) Within(ctx context.Context, fn func(context.Context) error) error {
	v, err := h.View(ctx)
	if err != nil {
		return err
	}
	if v == transaction.Active {
		return fn(ctx)
	}
	tx, e := h.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	h.begins++
	ctx, end, e := h.Enter(context.WithValue(ctx, txKey{}, tx), transaction.Active)
	if e != nil {
		return e
	}
	defer end()
	if e := fn(ctx); e != nil {
		return e
	}
	if e := tx.Commit(); e != nil {
		return e
	}
	if h.unknown {
		return errors.Join(transaction.ErrCommitUnknown, transaction.ErrUnique)
	}
	return nil
}
func setupDB(t *testing.T) (*testDB, *Repository) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "factors.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, ddl := range Schema() {
		if _, err := db.Exec(ddl); err != nil {
			t.Fatal(err)
		}
	}
	host := &testDB{DB: db}
	return host, &Repository{DB: host, Boundary: host, Tx: host}
}
func TestCommittedChallengeAndCredentialFreeReview(t *testing.T) {
	db, r := setupDB(t)
	ctx := t.Context()
	ledger := Ledger{DB: db}
	if err := r.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 2, 1, 2, 3, 123456789, time.UTC)
	clock := func() time.Time { return at }
	counts := func(c api.EmailChallenge, _ time.Time) (int, int, bool) { return c.Sends, c.Attempts, true }
	in := api.EmailReservationInput{Owner: "local@example.test", Email: "Local@example.test", Purpose: "signup", Code: "123456", Actor: "actor"}
	reserve := func() *api.DeliveryReservation {
		t.Helper()
		v, e := r.ReserveCommitted(ctx, in, clock, counts)
		if e != nil || v == nil {
			t.Fatal("reserve", e)
		}
		return v
	}
	first := reserve()
	if err := first.Finish(ctx, "accepted"); err != nil {
		t.Fatal(err)
	}
	if err := first.Finish(ctx, "accepted"); err != nil {
		t.Fatal("confirmation retry", err)
	}
	at = at.Add(time.Minute)
	in.Code = "000283"
	second := reserve()
	var prior string
	if err := db.QueryRow("SELECT json_extract(before_state,'$.code') FROM verification_email_challenges WHERE owner=?", in.Owner).Scan(&prior); err != nil || prior != "123456" {
		t.Fatal("missing private before-image", err)
	}

	matched, e := second.Restore(ctx)
	if !matched || e != nil {
		t.Fatal(matched, e)
	}
	if err := second.Resolve(ctx, "unknown", matched, e); err != nil {
		t.Fatal(err)
	}
	rows, err := ledger.Pending(ctx, at, "")
	if err != nil || len(rows) != 1 || rows[0].ID != second.ID || rows[0].Revision != 2 || rows[0].Restoration != "restored" || rows[0].ReservedAt.Nanosecond()%int(time.Millisecond) != 0 {
		t.Fatal(rows, err)
	}
	if ok, err := ledger.Acknowledge(ctx, second.ID, at.Add(-time.Millisecond), 2); ok || err != nil {
		t.Fatal("cutoff ignored", ok, err)
	}
	if ok, err := ledger.Acknowledge(ctx, second.ID, at, 1); ok || err != nil {
		t.Fatal("stale revision", ok, err)
	}
	if ok, err := ledger.Acknowledge(ctx, second.ID, at, 2); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := second.Resolve(ctx, "unknown", true, nil); err != nil {
		t.Fatal(err)
	}
	if rows, err := ledger.Pending(ctx, at, second.ID); err != nil || len(rows) != 0 {
		t.Fatal("closed cursor or idempotent report", rows, err)
	}
	at = at.Add(time.Minute)
	third := reserve()
	claimed, e := r.ClaimEmail(ctx, false, in.Owner, in.Purpose, at, 2, time.Minute)
	if e != nil || claimed.Code != in.Code {
		t.Fatal(claimed, e)
	}
	if m, e := third.Restore(ctx); m || e != nil {
		t.Fatal("overwrote later attempt", m, e)
	}
	if e := third.Resolve(ctx, "rejected", false, nil); e != nil {
		t.Fatal(e)
	}
	if e := r.ConsumeEmail(ctx, false, claimed); e != nil {
		t.Fatal(e)
	}
	if e := r.ConsumeEmail(ctx, false, claimed); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("double consumption", e)
	}
	if e := db.Within(ctx, func(tx context.Context) error {
		res, e := r.ReserveCommitted(tx, in, clock, counts)
		if res != nil {
			return errors.New("nested sendable receipt")
		}
		return e
	}); !errors.Is(e, transaction.ErrAlreadyJoined) {
		t.Fatal(e)
	}
	var foreign transaction.Owner
	alien, end, e := foreign.Enter(ctx, transaction.Active)
	if e != nil {
		t.Fatal(e)
	}
	defer end()
	if res, e := r.ReserveCommitted(alien, in, clock, counts); res != nil || !errors.Is(e, transaction.ErrForeignOwner) {
		t.Fatal("foreign sendable receipt", res, e)
	}
	at = at.Add(time.Minute)
	before := db.begins
	db.unknown = true
	if v, e := r.ReserveCommitted(ctx, in, clock, counts); v != nil || !errors.Is(e, transaction.ErrCommitUnknown) || db.begins != before+1 {
		t.Fatal("unconfirmed commit returned sendable or retried", v, e)
	}
	rows, e = ledger.Pending(ctx, at, "")
	if e != nil || len(rows) != 1 || rows[0].Outcome != "reserved" || rows[0].Restoration != "pending" {
		t.Fatal(rows, e)
	}
	cols, e := db.Query("SELECT * FROM verification_delivery_receipts LIMIT 0")
	if e != nil {
		t.Fatal(e)
	}
	defer cols.Close()
	names, e := cols.Columns()
	if e != nil {
		t.Fatal(e)
	}
	allowed := map[string]bool{"id": true, "kind": true, "outcome": true, "restoration": true, "reserved_at": true, "revision": true, "open": true, "reviewed_revision": true, "reviewed_at": true, "recorded_at": true}
	for _, name := range names {
		if !allowed[name] {
			t.Fatal("receipt field escaped", name)
		}
	}
}
