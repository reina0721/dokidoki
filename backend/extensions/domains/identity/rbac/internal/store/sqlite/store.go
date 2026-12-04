// Package sqlite implements the role and path read models and their write relations.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/grants"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Joined interface{ RequireJoined(context.Context) error }
type Accounts interface{ RoleMembershipSourceV1() string }
type Profiles interface{ RoleIdentitySourceV1() string }
type RoleWriter interface {
	SetRoles(context.Context, api.Subject, []string, int64) error
}
type Store struct {
	Database     Database
	Transactions transaction.Transactor
	Boundary     Joined
	Grants       RoleWriter
	Accounts     Accounts
	Profiles     Profiles
	Observer     telemetry.Observer
}

// A quoted identifier can only select the read model named by its owner.
func identifier(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }
func Schema() []string {
	return []string{
		`CREATE TABLE rbac_paths (
 row_id INTEGER PRIMARY KEY, wire_id TEXT NOT NULL UNIQUE DEFAULT (json_quote(lower(hex(randomblob(12))))) CHECK(json_valid(wire_id)),
 uuid TEXT NOT NULL UNIQUE, path TEXT NOT NULL UNIQUE, version INTEGER, type TEXT, color TEXT, description TEXT,
 creator TEXT NOT NULL DEFAULT '',editor TEXT NOT NULL DEFAULT '',created_ms INTEGER NOT NULL DEFAULT 0, edited_ms INTEGER NOT NULL DEFAULT 0
 ) STRICT`,
		`CREATE TABLE rbac_roles (
 row_id INTEGER PRIMARY KEY, wire_id TEXT NOT NULL UNIQUE DEFAULT (json_quote(lower(hex(randomblob(12))))) CHECK(json_valid(wire_id)),
 uuid TEXT NOT NULL UNIQUE, name TEXT NOT NULL UNIQUE, version INTEGER, type TEXT, color TEXT, description TEXT,
 creator TEXT NOT NULL DEFAULT '',editor TEXT NOT NULL DEFAULT '',created_ms INTEGER NOT NULL DEFAULT 0, edited_ms INTEGER NOT NULL DEFAULT 0,
 permissions_present INTEGER NOT NULL DEFAULT 1 CHECK(permissions_present IN (0,1))
 ) STRICT`,
		`CREATE TABLE rbac_role_paths(role_id INTEGER NOT NULL REFERENCES rbac_roles(row_id) ON DELETE CASCADE,
 ordinal INTEGER NOT NULL CHECK (ordinal>=0), path TEXT NOT NULL,PRIMARY KEY(role_id,ordinal)) STRICT`,
		`CREATE INDEX rbac_path_references ON rbac_role_paths(path,role_id)`,
	}
}

// A write reservation precedes every reference check. Competing grants and
// deletions serialize without attempting to upgrade an older read snapshot.
func (s Store) writer(tx context.Context) (Runner, error) {
	if err := s.Boundary.RequireJoined(tx); err != nil {
		return nil, err
	}
	run, err := s.Database.Runner(tx)
	if err != nil {
		return nil, err
	}
	if _, err := run.ExecContext(tx, "UPDATE rbac_roles SET edited_ms=edited_ms WHERE 0"); err != nil {
		return nil, err
	}
	return run, nil
}
func (s Store) write(ctx context.Context, action func(context.Context, Runner) error) error {
	return s.Transactions.Within(ctx, func(tx context.Context) error {
		run, err := s.writer(tx)
		if err != nil {
			return err
		}
		return action(tx, run)
	})
}

func (s Store) CreatePath(ctx context.Context, p api.RBACPath) (api.RBACPath, error) {
	r, err := s.Database.Runner(ctx)
	if err != nil {
		return p, err
	}
	_, err = r.ExecContext(ctx, `INSERT INTO rbac_paths(uuid,path,version,type,color,description,creator,editor,created_ms,edited_ms) VALUES (?,?,0,?,?,?,?,?,?,?)`, p.UUID, p.Path, p.Type, p.Color, p.Description, p.Creator, p.Editor, p.Created, p.Edited)
	p.ID = nil
	p.Version = nil
	return p, err
}
func (s Store) RemovePath(ctx context.Context, path string) (api.Deletion, error) {
	var matched bool
	err := s.write(ctx, func(tx context.Context, r Runner) error {
		var assigned bool
		if err := r.QueryRowContext(tx, "SELECT EXISTS(SELECT 1 FROM rbac_role_paths WHERE path=?)", path).Scan(&assigned); err != nil {
			return err
		}
		if assigned {
			return api.ErrRBACAssigned
		}
		var err error
		matched, err = remove(tx, r, "DELETE FROM rbac_paths WHERE path=?", path)
		return err
	})
	return api.DeleteResult(matched, err)
}
func remove(ctx context.Context, r Runner, query, name string) (bool, error) {
	res, err := r.ExecContext(ctx, query, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
func (s Store) RemoveRole(ctx context.Context, name string) (api.Deletion, error) {
	r, err := s.Database.Runner(ctx)
	if err != nil {
		return api.DeletionUnconfirmed, err
	}
	return api.DeleteResult(remove(ctx, r, "DELETE FROM rbac_roles WHERE name=?", name))
}
func (s Store) CreateRole(ctx context.Context, role api.RBACRole) (api.RBACRole, error) {
	err := s.write(ctx, func(tx context.Context, r Runner) error {
		var id int64
		var wire string
		err := r.QueryRowContext(tx, `INSERT INTO rbac_roles(uuid,name,version,type,color,description,creator,editor,created_ms,edited_ms,permissions_present)
 VALUES(?,?,?,?,?,?,?,?,?,?,?) RETURNING row_id,wire_id`, role.UUID, role.Name, role.Version, role.Type, role.Color, role.Description, role.Creator, role.Editor, role.Created, role.Edited, role.Permissions != nil).Scan(&id, &wire)
		if err != nil {
			return err
		}
		role.ID = json.RawMessage(wire)
		return addPaths(tx, r, id, role.Permissions)
	})
	return role, err
}
func addPaths(ctx context.Context, r Runner, id int64, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	values, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	_, err = r.ExecContext(ctx, `INSERT INTO rbac_role_paths(role_id,ordinal,path) SELECT ?,key,value FROM json_each(?)`, id, string(values))
	return err
}
func membersExist(ctx context.Context, r Runner, query string, values []string) error {
	if len(values) == 0 {
		return nil
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	var n int
	if err = r.QueryRowContext(ctx, query, string(raw)).Scan(&n); err != nil {
		return err
	}
	if n != len(values) {
		return api.ErrRBACReference
	}
	return nil
}
func (s Store) SetPermissions(ctx context.Context, name, actor string, paths []string, now int64) (api.RBACRole, error) {
	var role api.RBACRole
	err := s.write(ctx, func(tx context.Context, r Runner) error {
		if err := membersExist(tx, r, "SELECT count(*) FROM rbac_paths WHERE path IN(SELECT value FROM json_each(?))", paths); err != nil {
			return err
		}
		var id int64
		err := r.QueryRowContext(tx, `UPDATE rbac_roles SET editor=?,edited_ms=?,permissions_present=? WHERE name=? RETURNING row_id`, actor, now, paths != nil, name).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return api.ErrAbsent
		}
		if err != nil {
			return err
		}
		if _, err = r.ExecContext(tx, "DELETE FROM rbac_role_paths WHERE role_id=?", id); err != nil {
			return err
		}
		if err = addPaths(tx, r, id, paths); err != nil {
			return err
		}
		role, err = readRole(r.QueryRowContext(tx, "SELECT "+roleColumns+" FROM rbac_roles r WHERE r.row_id=?", id))
		return err
	})
	return role, err
}
func (s Store) SetUserRoles(ctx context.Context, actor api.Subject, roles []string, now int64) error {
	assign := grants.Membership{Within: s.Transactions.Within, Accounts: s.Grants, LockRoles: func(tx context.Context, names []string) error {
		r, err := s.writer(tx)
		if err != nil {
			return err
		}
		return membersExist(tx, r, "SELECT count(*) FROM rbac_roles WHERE name IN(SELECT value FROM json_each(?))", names)
	}}
	err := assign.Assign(ctx, actor, roles, now)
	var missing interface{ AccountAbsent() bool }
	if errors.Is(err, transaction.ErrNotFound) || errors.As(err, &missing) && missing.AccountAbsent() {
		return errors.Join(api.ErrAbsent, err)
	}
	return err
}
