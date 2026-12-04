package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Accounts interface {
	ValidEmail(string) bool
	FactorSession(context.Context, string, string) (string, string, string, string, string, error)
	FactorByEmail(context.Context, string) (string, string, string, string, string, error)
	EnrollFactor(context.Context, string, string, string, int64) error
	FinishTOTPLogin(context.Context, string, string, bool, int64) error
	DisableFactor(context.Context, string, string, string, string, int64) error
}
type Repository struct {
	DB       Database
	Tx       transaction.Transactor
	Boundary transaction.Boundary
	Accounts Accounts
	Waiter   clock.Waiter
}

func Schema() []string {
	return []string{
		`CREATE TABLE verification_email_challenges(
 kind TEXT NOT NULL CHECK(kind IN ('general','factor')),owner TEXT NOT NULL,id TEXT NOT NULL UNIQUE,
 purpose TEXT NOT NULL,code TEXT NOT NULL,created_ms INTEGER NOT NULL,last_attempt_ms INTEGER,
 sends INTEGER NOT NULL,attempts INTEGER NOT NULL,used INTEGER NOT NULL CHECK(used IN(0,1)),
 generation TEXT NOT NULL,before_state TEXT CHECK(before_state IS NULL OR json_valid(before_state)),email TEXT NOT NULL,actor TEXT NOT NULL,PRIMARY KEY(kind,owner)) STRICT`,
		`CREATE UNIQUE INDEX verification_challenge_creation ON verification_email_challenges(kind,created_ms)`,
		`CREATE UNIQUE INDEX verification_general_email ON verification_email_challenges(email) WHERE kind='general'`,
		`CREATE TABLE verification_totp_devices(id TEXT PRIMARY KEY,uuid TEXT NOT NULL,enabled INTEGER NOT NULL CHECK(enabled IN(0,1)),secret TEXT NOT NULL,otp_auth TEXT NOT NULL UNIQUE,recovery TEXT NOT NULL DEFAULT '',created_ms INTEGER NOT NULL,edited_ms INTEGER NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,last_attempt_ms INTEGER NOT NULL,UNIQUE(uuid,secret)) STRICT`,
		`CREATE TABLE verification_totp_backups(device_id TEXT NOT NULL REFERENCES verification_totp_devices(id) ON DELETE CASCADE,position INTEGER NOT NULL CHECK(position>=0),hash TEXT NOT NULL,PRIMARY KEY(device_id,position)) STRICT`,
		`CREATE INDEX verification_totp_backup_lookup ON verification_totp_backups(device_id,hash)`,
		`CREATE TABLE verification_delivery_receipts(id TEXT PRIMARY KEY CHECK(length(id)=24 AND id NOT GLOB '*[^0-9a-f]*' AND id<>'000000000000000000000000'),kind TEXT NOT NULL CHECK(kind IN('general','factor')),reserved_at INTEGER NOT NULL,outcome TEXT NOT NULL,restoration TEXT NOT NULL,revision INTEGER NOT NULL CHECK(revision>=1),open INTEGER NOT NULL CHECK(open IN(0,1)),reviewed_revision INTEGER,reviewed_at INTEGER,recorded_at INTEGER,
 CHECK((outcome='reserved' AND restoration='pending') OR (outcome='accepted' AND restoration='none') OR (outcome IN('pre_send','rejected','unknown') AND restoration IN('restored','superseded','failed')))) STRICT`,
		`CREATE INDEX verification_receipt_review ON verification_delivery_receipts(open,reserved_at,id)`,
		`CREATE VIEW verification_challenge_retention AS
     SELECT kind,used,created_ms,coalesce(last_attempt_ms,created_ms) AS attempt_ms,
            last_attempt_ms IS NULL AS uses_issue_time,code<>'' AS code_present,
            sends>0 AS sends_positive,attempts>0 AS attempts_positive
       FROM verification_email_challenges`,
		`CREATE VIEW verification_device_retention AS
     SELECT enabled,secret<>'' AS secret_present,otp_auth<>'' AS uri_present,
            EXISTS (SELECT 1 FROM verification_totp_backups b WHERE b.device_id=d.id) AS backup_present,
            recovery<>'' AS recovery_present FROM verification_totp_devices d`,
	}
}
func newID() string {
	var b [12]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type absent struct{ cause error }

func (e absent) Error() string          { return "verification state absent" }
func (e absent) Unwrap() error          { return e.cause }
func (e absent) BusinessRejected() bool { return true }
func classify(err error) error {
	if err == nil {
		return nil
	}
	if fault.Is(err, transaction.ErrCommitUnknown) || fault.Is(err, transaction.ErrConflict) {
		return err
	}
	if fault.Is(err, sql.ErrNoRows) || fault.Is(err, transaction.ErrNotFound) {
		return absent{err}
	}

	return err
}
func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return absent{sql.ErrNoRows}
	}
	return err
}
func (r *Repository) exec(ctx context.Context, q string, args ...any) error {
	run, e := r.DB.Runner(ctx)
	if e != nil {
		return e
	}
	return changed(run.ExecContext(ctx, q, args...))
}
func (r *Repository) ValidEmail(email string) bool { return r.Accounts.ValidEmail(email) }
func account(uuid, email, lower, kind, password string, err error) (api.FactorAccount, error) {
	return api.FactorAccount{UUID: uuid, Email: email, EmailLower: lower, Type: kind, Password: password}, classify(err)
}
func (r *Repository) Session(ctx context.Context, uuid, token string) (api.FactorAccount, error) {
	return account(r.Accounts.FactorSession(ctx, uuid, token))
}
func (r *Repository) AccountByEmail(ctx context.Context, lower string) (api.FactorAccount, error) {
	return account(r.Accounts.FactorByEmail(ctx, lower))
}

var invalid = errors.New("invalid verification delivery statement")
var conflict = errors.New("verification delivery statement no longer matches")
