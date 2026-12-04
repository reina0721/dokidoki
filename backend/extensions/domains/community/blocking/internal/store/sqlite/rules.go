package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Profiles interface{ CommunityProfileSourceV1() string }
type Joined interface{ RequireJoined(context.Context) error }
type Blocks struct {
	Boundary Joined
	DB       Database
	Tx       transaction.Transactor
	Observer telemetry.Observer
	Profiles Profiles
	Tags     list.TagDocuments
}

func Schema() []string {
	return []string{
		`CREATE TABLE block_rules(rule_key INTEGER PRIMARY KEY,wire_id TEXT NOT NULL UNIQUE DEFAULT(json_quote(lower(hex(randomblob(12))))) CHECK(json_valid(wire_id)),owner_uuid TEXT,owner_uid INTEGER,kind TEXT,value TEXT,created_ms INTEGER,created_json TEXT CHECK(json_valid(created_json)),value_json TEXT CHECK(json_valid(value_json))) STRICT`,
		`CREATE INDEX block_rules_created ON block_rules(created_ms)`,
		`CREATE INDEX block_rules_match ON block_rules(owner_uuid,kind,value)`,
		`CREATE INDEX block_rules_page ON block_rules(owner_uuid,kind,created_ms DESC)`,
		`CREATE INDEX block_rules_incoming ON block_rules(owner_uid,kind,value)`,
		`CREATE TABLE block_archive(wire_id TEXT PRIMARY KEY,owner_uuid TEXT,owner_uid INTEGER,kind TEXT,value TEXT,value_json TEXT,actor_uuid TEXT,actor_uid INTEGER,created_ms INTEGER NOT NULL,version INTEGER NOT NULL) STRICT`}
}
func (s *Blocks) ReserveWrite(ctx context.Context) error {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE block_rules SET rule_key=rule_key WHERE 0")
	return err
}
func (s *Blocks) Change(ctx context.Context, actor string, uid int64, m rules.BlockMutation, value string, now int64) error {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	if m.Remove {
		return archive(ctx, db, actor, uid, m.Kind, value, now)
	}
	var n int64
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM block_rules WHERE owner_uuid=? AND kind=? LIMIT ?)`, actor, m.Kind, m.MaxBeforeInsert+1).Scan(&n)
	if err != nil {
		return err
	}
	if n > m.MaxBeforeInsert {
		return rules.ErrBlockQuota
	}
	var exists bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM block_rules WHERE owner_uuid=? AND kind=? AND value=?)`, actor, m.Kind, value).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return rules.ErrBlockExists
	}
	_, err = db.ExecContext(ctx, `INSERT INTO block_rules(owner_uuid,owner_uid,kind,value,created_ms) VALUES(?,?,?,?,?)`, actor, uid, m.Kind, value, now)
	return err
}
func archive(ctx context.Context, db Runner, actor string, uid int64, kind rules.BlockKind, value string, now int64) error {
	var key int64
	err := db.QueryRowContext(ctx, `SELECT rule_key FROM block_rules WHERE owner_uuid=? AND kind=? AND value=? ORDER BY rule_key LIMIT 1`, actor, kind, value).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return rules.ErrBlockMissing
	}
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO block_archive(wire_id,owner_uuid,owner_uid,kind,value,value_json,actor_uuid,actor_uid,created_ms,version) SELECT wire_id,owner_uuid,owner_uid,kind,value,value_json,?,?,?,0 FROM block_rules WHERE rule_key=?`, actor, uid, now, key)
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, "DELETE FROM block_rules WHERE rule_key=?", key)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return rules.ErrBlockMissing
	}
	return err
}
func (s *Blocks) VisitRules(ctx context.Context, owner string, visit func(string, *string) error) error {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT coalesce(kind,''),value,value_json FROM block_rules WHERE owner_uuid=? ORDER BY rule_key`, owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var value *string
		var historical []byte
		if err = rows.Scan(&kind, &value, &historical); err != nil {
			return err
		}
		if historical != nil {
			if err = json.Unmarshal(historical, &value); err != nil {
				return err
			}
		}
		if err = visit(kind, value); err != nil {
			return err
		}
	}
	return rows.Err()
}
func (s *Blocks) BlockRelations(ctx context.Context, viewer, target string, uid int64) (bool, bool, bool, error) {
	db, err := s.DB.Runner(ctx)
	if err != nil {
		return false, false, false, err
	}
	var blocked, incoming, hidden bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM block_rules WHERE owner_uuid=? AND kind='block' AND value=?),EXISTS(SELECT 1 FROM block_rules WHERE owner_uid=? AND kind='block' AND value=?),EXISTS(SELECT 1 FROM block_rules WHERE owner_uuid=? AND kind='hide' AND value=?)`, viewer, target, uid, viewer, viewer, target).Scan(&blocked, &incoming, &hidden)
	return blocked, incoming, hidden, err
}
func (s *Blocks) Inspection() maintenance.Inspection {
	return maintenance.Inspection{ID: "blocking", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		db, err := s.DB.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var out []maintenance.Finding
		for _, x := range []struct{ id, name, cols string }{{"blocking.created", "block_rules_created", "created_ms"}, {"blocking.rule", "block_rules_match", "owner_uuid,kind,value"}, {"blocking.list", "block_rules_page", "owner_uuid,kind,created_ms"}} {
			var match bool
			err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_index_list('block_rules') WHERE name=? AND "unique"=0 AND (SELECT group_concat(name,',' ORDER BY seqno) FROM pragma_index_info(?))=?)`, x.name, x.name, x.cols).Scan(&match)
			if err != nil {
				return nil, err
			}
			var n int64
			if match {
				n = 1
			}
			out = append(out, maintenance.Finding{ID: x.id, Class: "sqlite.index", Dimension: x.name, Count: n})
		}
		return out, nil
	}}
}
