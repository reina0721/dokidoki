package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/auditstore/internal/policy"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type Setups interface{ AddSetup(Setup) error }
type Settings struct {
	Logical string
	Days    int
}
type Destination struct {
	Config Settings
	DB     Database
	Clock  clock.Source
}

func Parse(ctx context.Context, s config.Section) (Settings, error) {
	id, _ := s.Lookup("AUDIT_DESTINATION_ID")
	days, _ := s.Lookup("AUDIT_RETENTION_DAYS")
	if id == "" && days == "" {
		return Settings{}, ctx.Err()
	}
	if !policy.Name(id) {
		return Settings{}, &config.FieldError{Field: "AUDIT_DESTINATION_ID"}
	}
	retention, err := policy.Days(days)
	if err != nil {
		return Settings{}, err
	}
	return Settings{id, retention}, ctx.Err()
}

const table = `CREATE TABLE audit_facts(id TEXT PRIMARY KEY,correlation_id TEXT NOT NULL,action TEXT NOT NULL,actor TEXT NOT NULL,object TEXT NOT NULL,outcome TEXT NOT NULL,occurred_at INTEGER NOT NULL,confirmed_at INTEGER NOT NULL,expires_at INTEGER NOT NULL) WITHOUT ROWID`
const noReplace = `CREATE TRIGGER audit_no_replace BEFORE INSERT ON audit_facts WHEN EXISTS(SELECT 1 FROM audit_facts WHERE id=NEW.id) BEGIN SELECT RAISE(ABORT,'immutable audit fact'); END`
const immutable = `CREATE TRIGGER audit_no_update BEFORE UPDATE ON audit_facts BEGIN SELECT RAISE(ABORT,'immutable audit fact'); END`
const retention = `CREATE TRIGGER audit_no_early_delete BEFORE DELETE ON audit_facts WHEN OLD.expires_at > CAST(unixepoch('subsec')*1000 AS INTEGER) BEGIN SELECT RAISE(ABORT,'unexpired audit fact'); END`

func Schema(s Setups) error {
	return s.AddSetup(Setup{ID: "audit-facts", Version: 1, Statements: []string{
		`CREATE TABLE audit_destination(singleton INTEGER PRIMARY KEY CHECK(singleton=1), lineage TEXT NOT NULL)`,
		`INSERT INTO audit_destination VALUES(1,lower(hex(randomblob(16))))`, table, `CREATE INDEX audit_confirmed_expiry ON audit_facts(expires_at)`, immutable, retention, noReplace,
	}})
}

func (d *Destination) Enabled() bool { return d.Config.Logical != "" }
func (d *Destination) RequireJoined(ctx context.Context) error {
	r, err := d.DB.Runner(ctx)
	if err != nil {
		return err
	}
	if _, ok := r.(*sql.Tx); !ok {
		return transaction.ErrNotJoined
	}
	return nil
}
func (d *Destination) Prepare(ctx context.Context) (audit.DestinationIdentity, error) {
	if d.DB == nil {
		return audit.DestinationIdentity{}, errors.New("missing SQL audit destination")
	}
	r, err := d.DB.Runner(ctx)
	if err != nil {
		return audit.DestinationIdentity{}, err
	}
	var lineage string
	if err := r.QueryRowContext(ctx, `SELECT lineage FROM audit_destination WHERE singleton=1`).Scan(&lineage); err != nil || !audit.HexID(lineage) {
		return audit.DestinationIdentity{}, errors.New("SQL audit identity unavailable")
	}
	for _, rule := range []struct{ name, sql string }{{"audit_no_update", immutable}, {"audit_no_early_delete", retention}, {"audit_no_replace", noReplace}} {
		var definition string
		if err := r.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type='trigger' AND name=? AND tbl_name='audit_facts'`, rule.name).Scan(&definition); err != nil || definition != rule.sql {
			return audit.DestinationIdentity{}, errors.New("SQL audit immutability guard unavailable")
		}
	}
	return audit.DestinationIdentity{Logical: d.Config.Logical, Physical: "sqlite." + lineage, Explicit: true}, nil
}
func (d *Destination) Append(ctx context.Context, f audit.Fact) error {
	r, err := d.DB.Runner(ctx)
	if err != nil {
		return err
	}
	confirmed, expires := audit.Confirmation(clock.Now(d.Clock), d.Config.Days)
	result, err := r.ExecContext(ctx, `INSERT INTO audit_facts(id,correlation_id,action,actor,object,outcome,occurred_at,confirmed_at,expires_at) SELECT ?,?,?,?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM audit_facts WHERE id=?)`, f.ID, f.CorrelationID, f.Action, f.Actor, f.Object, f.Outcome, f.OccurredAt.UTC().Truncate(time.Millisecond).UnixMilli(), confirmed.UnixMilli(), expires.UnixMilli(), f.ID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 1 {
		return err
	}
	return d.confirm(ctx, r, f)
}
func (d *Destination) confirm(ctx context.Context, r Runner, f audit.Fact) error {
	var stored audit.Fact
	err := r.QueryRowContext(ctx, `SELECT id,correlation_id,action,actor,object,outcome FROM audit_facts WHERE id=?`, f.ID).Scan(&stored.ID, &stored.CorrelationID, &stored.Action, &stored.Actor, &stored.Object, &stored.Outcome)
	if err != nil {
		return err
	}
	if !audit.SameFact(f, stored) {
		return audit.ErrFactConflict
	}
	return nil
}

// Expire removes only facts whose confirmed retention deadline has passed.
// The immutable trigger separately enforces the file engine's clock cutoff.
func (d *Destination) Expire(ctx context.Context) error {
	r, err := d.DB.Runner(ctx)
	if err != nil {
		return err
	}
	_, err = r.ExecContext(ctx, `DELETE FROM audit_facts WHERE id IN (SELECT id FROM audit_facts WHERE expires_at<=min(?,CAST(unixepoch('subsec')*1000 AS INTEGER)) ORDER BY expires_at LIMIT 256)`, clock.Now(d.Clock).UnixMilli())
	return err
}

func (d *Destination) RunRetention(ctx context.Context) error {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := d.Expire(ctx); err != nil && ctx.Err() == nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
