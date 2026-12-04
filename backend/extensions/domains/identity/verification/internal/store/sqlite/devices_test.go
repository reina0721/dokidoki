package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type testAccounts struct {
	Accounts
	db *testDB
}

func (a testAccounts) EnrollFactor(ctx context.Context, uuid, token, kind string, at int64) error {
	if e := a.db.RequireJoined(ctx); e != nil {
		return e
	}
	run, e := a.db.Runner(ctx)
	if e != nil {
		return e
	}
	return changed(run.ExecContext(ctx, "UPDATE fixture_factors SET kind=? WHERE uuid=? AND token=?", kind, uuid, token))
}
func (a testAccounts) FinishTOTPLogin(ctx context.Context, uuid, token string, recovery bool, at int64) error {
	if e := a.db.RequireJoined(ctx); e != nil {
		return e
	}
	run, e := a.db.Runner(ctx)
	if e != nil {
		return e
	}
	return changed(run.ExecContext(ctx, "UPDATE fixture_factors SET logins=logins+1 WHERE uuid=? AND token=?", uuid, token))
}
func TestTOTPDeviceAndAccountCommitTogether(t *testing.T) {
	db, r := setupDB(t)
	r.Accounts = testAccounts{db: db}
	ctx := t.Context()
	if _, e := db.Exec("CREATE TABLE fixture_factors(uuid TEXT PRIMARY KEY,token TEXT,kind TEXT,logins INTEGER)"); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec("INSERT INTO fixture_factors VALUES('user','ok','',0)"); e != nil {
		t.Fatal(e)
	}
	at := time.Now()
	clock := func() time.Time { return at }
	if e := r.SavePendingTOTP(ctx, "user", "test-key", "local:test", at.UnixMilli()); e != nil {
		t.Fatal(e)
	}
	d, e := r.ClaimTOTP(ctx, "user", "local:test", at, 1, time.Hour)
	if e != nil || d.Enabled {
		t.Fatal(d, e)
	}
	if _, e = r.ClaimTOTP(ctx, "user", "local:test", at, 1, time.Hour); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("uncharged attempt", e)
	}
	if e = r.ConfirmTOTP(ctx, "user", "ok", api.TOTPDevice{ID: "missing"}, nil, "", at.UnixMilli()); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal(e)
	}
	var kind string
	if e := db.QueryRow("SELECT kind FROM fixture_factors").Scan(&kind); e != nil || kind != "" {
		t.Fatal("partial confirmation", kind, e)
	}
	if e = r.ConfirmTOTP(ctx, "user", "ok", d, []string{"a", "b"}, "recovery", at.UnixMilli()); e != nil {
		t.Fatal(e)
	}
	d, e = r.EnabledTOTP(ctx, "user")
	if e != nil || !d.Enabled || len(d.Backups) != 2 {
		t.Fatal(d, e)
	}
	proof := api.VerifiedTOTP{Device: d, BackupHash: "b"}
	if e = r.CompleteTOTPLogin(ctx, "user", "ok", proof, clock); e != nil {
		t.Fatal(e)
	}
	if e = r.CompleteTOTPLogin(ctx, "user", "ok", proof, clock); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("reused backup", e)
	}
	var logins int
	if e := db.QueryRow("SELECT logins FROM fixture_factors").Scan(&logins); e != nil || logins != 1 {
		t.Fatal("login did not roll back", logins, e)
	}
	proof = api.VerifiedTOTP{Device: d, Recovery: true}
	if e = r.CompleteTOTPLogin(ctx, "user", "wrong", proof, clock); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal(e)
	}
	if enabled, e := r.HasEnabledTOTP(ctx, "user"); !enabled || e != nil {
		t.Fatal("device deletion did not roll back", enabled, e)
	}
	if e = r.CompleteTOTPLogin(ctx, "user", "ok", proof, clock); e != nil {
		t.Fatal(e)
	}
	if enabled, e := r.HasEnabledTOTP(ctx, "user"); enabled || e != nil {
		t.Fatal("recovery retained device", enabled, e)
	}
}
