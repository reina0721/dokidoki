package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

// These are additional preparations. Existing account rows and the original
// accounts schema fingerprint remain readable by the previous release.
func MaintenanceSchema() []string {
	return []string{
		`CREATE TABLE account_uid_sequence (singleton INTEGER PRIMARY KEY CHECK(singleton=1), value INTEGER NOT NULL CHECK(value>=0)) STRICT`,
		`CREATE TABLE account_credentials (
			uuid TEXT PRIMARY KEY REFERENCES accounts(uuid) ON DELETE CASCADE,
			password_digest TEXT, password_hint TEXT, authenticator_type TEXT
		) STRICT`,
		`CREATE VIEW account_retention AS SELECT
			coalesce(a.bootstrap_hint<>'',0) AS bootstrap_hint_present,
			coalesce(c.authenticator_type<>'',0) AS factor_configured,
			coalesce(c.password_digest<>'',0) AS password_digest_present,
			coalesce(c.password_hint<>'',0) AS password_hint_present,
			coalesce(a.token<>'',0) AS token_present
			FROM accounts a LEFT JOIN account_credentials c ON a.uuid=c.uuid`,
	}
}

func Inspection(db Database) maintenance.Inspection {
	return maintenance.Inspection{ID: "accounts", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		run, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		// Report observed SQLite constraints and storage types for the UID
		// allocator. Other backends have their own catalog and types.
		var unique, invalid int64
		err = run.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list('accounts') AS idx
			WHERE idx."unique"=1 AND idx.partial=0 AND
			(SELECT count(*) FROM pragma_index_info(idx.name))=1 AND
			(SELECT name FROM pragma_index_info(idx.name) LIMIT 1)='uid'`).Scan(&unique)
		if err != nil {
			return nil, err
		}
		err = run.QueryRowContext(ctx, `SELECT count(*) FROM accounts WHERE uid IS NULL OR uid<=0`).Scan(&invalid)
		if err != nil {
			return nil, err
		}
		return []maintenance.Finding{
			{ID: "accounts.uid", Class: "sqlite.unique-index", Dimension: "uid", Count: unique},
			{ID: "accounts.uid", Class: "data.invalid-uid", Dimension: "uid", Count: invalid},
		}, nil
	}}
}

func Retention(db Database) maintenance.Retention {
	return maintenance.Retention{ID: "accounts", Version: 1, Count: func(ctx context.Context, _ time.Time) ([]maintenance.Tally, error) {
		run, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var counts [6]int64
		err = run.QueryRowContext(ctx, `SELECT coalesce(sum(bootstrap_hint_present),0),
			coalesce(sum(factor_configured),0),coalesce(sum(password_digest_present),0),
			coalesce(sum(password_hint_present),0),count(*),coalesce(sum(token_present),0)
			FROM account_retention`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5])
		if err != nil {
			return nil, err
		}
		var rows []maintenance.Tally
		for i, label := range []string{"bootstrapHintPresent", "factorConfigured", "passwordDigestPresent", "passwordHintPresent", "records", "tokenPresent"} {
			rows = append(rows, maintenance.Tally{Group: "retention-accounts-auth", Class: label, Count: counts[i]})
		}
		return rows, nil
	}}
}

type Joined interface{ RequireJoined(context.Context) error }

func UIDRepair(db Database, tx Joined) (maintenance.Repair, error) {
	// The v1 token starts with a format byte followed by the last account's
	// binary-collated UUID. It is independent of the Mongo BSON key cursor.
	definition := fmt.Sprintf("%x", sha256.Sum256([]byte("sqlite/accounts.uid/v1/uuid-binary:1/positive-int64/counter:user/max-preserve")))
	check := func(p maintenance.Checkpoint) bool {
		return p.Phase <= 2 && p.Cursor == 0 && (len(p.Token) == 0 || (p.Phase == 0 && p.Token[0] == 1))
	}
	return maintenance.NewRepair("accounts.uid", 1, definition, check, func(ctx context.Context, p maintenance.Checkpoint, b maintenance.Batch) (maintenance.Checkpoint, bool, error) {
		if err := tx.RequireJoined(ctx); err != nil {
			return p, false, err
		}
		run, err := db.Runner(ctx)
		if err != nil {
			return p, false, err
		}
		switch p.Phase {
		case 0:
			err = scanUIDs(ctx, run, &p, b.Limit)
			return p, false, err
		case 1:
			var invalid int64
			err = run.QueryRowContext(ctx, "SELECT count(*) FROM account_uid_sequence WHERE value<0").Scan(&invalid)
			p.Invalid += invalid
			p.Phase++
			return p, p.Invalid > 0, err
		default:
			var counter sql.NullInt64
			var highest int64
			err = run.QueryRowContext(ctx, `SELECT (SELECT value FROM account_uid_sequence WHERE singleton=1),
				coalesce((SELECT max(uid) FROM accounts),0)`).Scan(&counter, &highest)
			if err != nil {
				return p, false, err
			}
			p.Checked++
			if highest <= counter.Int64 {
				return p, true, nil
			}
			p.Pending++
			if b.Apply {
				_, err = run.ExecContext(ctx, `INSERT INTO account_uid_sequence(singleton,value) VALUES(1,?)
					ON CONFLICT(singleton) DO UPDATE SET value=excluded.value WHERE value<excluded.value`, highest)
				if err != nil {
					return p, false, err
				}
				p.Changed++
			}
			return p, true, nil
		}
	})
}

func scanUIDs(ctx context.Context, run Runner, p *maintenance.Checkpoint, limit int) error {
	query := "SELECT uuid,uid FROM accounts"
	var args []any
	if len(p.Token) > 0 {
		query += " WHERE uuid>?"
		args = append(args, string(p.Token[1:]))
	}
	query += " ORDER BY uuid LIMIT ?"
	rows, err := run.QueryContext(ctx, query, append(args, limit)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	n := 0
	var last string
	for rows.Next() {
		var uid sql.NullInt64
		if err := rows.Scan(&last, &uid); err != nil {
			return err
		}
		if !uid.Valid || uid.Int64 < 1 {
			p.Invalid++
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if n == limit {
		p.Token = append([]byte{1}, last...)
	} else {
		p.Token = nil
		p.Phase++
	}
	return nil
}
