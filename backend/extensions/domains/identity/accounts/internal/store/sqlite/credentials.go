package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

type Store struct {
	Subjects
	Transactions transaction.Transactor
	Boundary     Joined
}

func CredentialSchema() []string {
	return []string{
		"ALTER TABLE accounts ADD COLUMN wire_id TEXT CHECK(wire_id IS NULL OR json_valid(wire_id))",
		"ALTER TABLE accounts ADD COLUMN roles_form TEXT NOT NULL DEFAULT 'missing' CHECK(roles_form IN ('missing','null','array','legacy'))",
		"ALTER TABLE accounts ADD COLUMN created_ms INTEGER",
		"ALTER TABLE accounts ADD COLUMN edited_ms INTEGER",
		"ALTER TABLE accounts ADD COLUMN password_updated_ms INTEGER",
		"ALTER TABLE accounts ADD COLUMN profile_fields TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(profile_fields))",
		"UPDATE accounts SET wire_id=json_quote(lower(hex(randomblob(12)))) WHERE wire_id IS NULL",
		"CREATE UNIQUE INDEX accounts_wire_id ON accounts(wire_id)",
		`CREATE TRIGGER accounts_assign_wire_id AFTER INSERT ON accounts WHEN NEW.wire_id IS NULL
	 BEGIN UPDATE accounts SET wire_id=json_quote(lower(hex(randomblob(12)))) WHERE uuid=NEW.uuid; END`,
		"ALTER TABLE account_credentials ADD COLUMN email TEXT COLLATE BINARY",
		"ALTER TABLE account_credentials ADD COLUMN email_lower TEXT COLLATE BINARY",
		"ALTER TABLE account_credentials ADD COLUMN version INTEGER",
		"CREATE UNIQUE INDEX account_email ON account_credentials(email)",
		"CREATE UNIQUE INDEX account_email_lower ON account_credentials(email_lower)",
		`CREATE TABLE account_role(account_key TEXT NOT NULL REFERENCES accounts(uuid) ON DELETE CASCADE, role_key TEXT NOT NULL COLLATE BINARY, ordinal INTEGER NOT NULL CHECK(ordinal>=0), PRIMARY KEY(account_key,ordinal)) STRICT, WITHOUT ROWID`,
		`CREATE INDEX account_role_by_name ON account_role(role_key,account_key)`,
		`CREATE VIEW account_rbac_members AS SELECT a.uid,a.uuid,a.wire_id,CASE a.roles_form
 WHEN 'array' THEN (SELECT json_group_array(r.role_key ORDER BY r.ordinal) FROM account_role r WHERE r.account_key=a.uuid)
 WHEN 'null' THEN 'null' WHEN 'legacy' THEN a.profile_fields->'$.roles' END AS roles_json FROM accounts a`,
		reviewViewDDL,
	}
}

func (s Store) NextUID(ctx context.Context) (int64, error) {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return 0, err
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return 0, err
	}
	var next int64
	err = run.QueryRowContext(ctx, `INSERT INTO account_uid_sequence(singleton,value) VALUES(1,1)
	ON CONFLICT(singleton) DO UPDATE SET value=value+1 RETURNING value`).Scan(&next)
	return next, err
}
func (s Store) InsertAccount(ctx context.Context, a api.Credentials) error {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	_, err = run.ExecContext(ctx, `INSERT INTO accounts(uuid,uid,token,bootstrap_hint,roles_form,created_ms,password_updated_ms,edited_ms) VALUES(?,?,?,?,?,?,?,?)`, a.UUID, a.UID, a.Token, a.Hint, roleForm(a.Roles), a.Created, a.PasswordUpdated, a.Edited)
	if err != nil {
		return err
	}
	if err := insertRoles(ctx, run, a.UUID, a.Roles); err != nil {
		return err
	}
	_, err = run.ExecContext(ctx, `INSERT INTO account_credentials(uuid,email,email_lower,password_digest,password_hint,authenticator_type,version) VALUES(?,?,?,?,?,?,?)`, a.UUID, a.Email, a.EmailLower, a.Password, a.PasswordHint, a.Factor, a.Version)
	return err
}
func (s Store) EmailExists(ctx context.Context, email string) (bool, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var exists bool
	err = run.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_credentials WHERE email_lower=?)", strings.ToLower(email)).Scan(&exists)
	return exists, err
}

const credentials = `SELECT a.uuid,a.uid,coalesce(c.email,''),coalesce(c.email_lower,''),coalesce(c.password_digest,''),c.password_hint,coalesce(a.token,''),coalesce(a.bootstrap_hint,''),
	coalesce(m.roles_json,'null'),coalesce(c.authenticator_type,''),coalesce(a.created_ms,0),coalesce(a.password_updated_ms,0),coalesce(a.edited_ms,0),coalesce(c.version,0)
	FROM accounts a JOIN account_rbac_members m ON m.uuid=a.uuid LEFT JOIN account_credentials c ON c.uuid=a.uuid WHERE `

func (s Store) lookup(ctx context.Context, where string, args ...any) (api.Credentials, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return api.Credentials{}, err
	}
	var a api.Credentials
	var roles string
	err = run.QueryRowContext(ctx, credentials+where, args...).Scan(&a.UUID, &a.UID, &a.Email, &a.EmailLower, &a.Password, &a.PasswordHint, &a.Token, &a.Hint, &roles, &a.Factor, &a.Created, &a.PasswordUpdated, &a.Edited, &a.Version)
	if err != nil {
		return api.Credentials{}, normalizeMissing(err)
	}
	err = json.Unmarshal([]byte(roles), &a.Roles)
	return a, err
}
func (s Store) ByEmail(ctx context.Context, email string) (api.Credentials, error) {
	return s.lookup(ctx, "c.email_lower=?", strings.ToLower(email))
}
func (s Store) BySession(ctx context.Context, uuid, token string) (api.Credentials, error) {
	if uuid == "" || token == "" {
		return api.Credentials{}, missingAccount{}
	}
	return s.lookup(ctx, "a.uuid=? AND a.token=?", uuid, token)
}
func (s Store) Logout(ctx context.Context, uuid, token, next, hint string, at int64) error {
	_, err := s.LogoutMatched(ctx, uuid, token, next, hint, at)
	return err
}
func (s Store) LogoutMatched(ctx context.Context, uuid, token, next, hint string, at int64) (bool, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	res, err := run.ExecContext(ctx, "UPDATE accounts SET token=?,bootstrap_hint=?,edited_ms=? WHERE uuid=? AND token=?", next, hint, at, uuid, token)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Both halves of a credential rotation are conditional on the same serializable
// snapshot. Start with the guarded account write before reading or updating
// the credential row to avoid a read-to-write lock upgrade.
func (s Store) change(ctx context.Context, update string, values []any, predicate string, match []any, credential string, args []any) error {
	return s.Transactions.Within(ctx, func(tx context.Context) error {
		run, err := s.DB.Runner(tx)
		if err != nil {
			return err
		}
		var uuid string
		err = run.QueryRowContext(tx, "UPDATE accounts SET "+update+" WHERE "+predicate+" RETURNING uuid", append(values, match...)...).Scan(&uuid)
		if err != nil {
			return normalizeMissing(err)
		}
		if credential != "" {
			_, err = run.ExecContext(tx, credential, append(args, uuid)...)
		}
		return err
	})
}
func guarded(a api.Credentials) (string, []any) {
	where := "uuid=? AND token=? AND EXISTS(SELECT 1 FROM account_credentials c WHERE c.uuid=accounts.uuid AND c.email_lower=? AND c.password_digest=?"
	args := []any{a.UUID, a.Token, a.EmailLower, a.Password}
	if a.Factor != "" {
		where += " AND c.authenticator_type=?"
		args = append(args, a.Factor)
	}
	return where + ")", args
}
func (s Store) SetEmail(ctx context.Context, a api.Credentials, email string, at int64) error {
	where, args := guarded(a)
	return s.change(ctx, "edited_ms=?", []any{at}, where, args, "UPDATE account_credentials SET email=?,email_lower=? WHERE uuid=?", []any{email, strings.ToLower(email)})
}
func (s Store) SetPassword(ctx context.Context, a api.Credentials, password, token, hint string, at int64) error {
	where, args := guarded(a)
	return s.change(ctx, "token=?,bootstrap_hint=?,password_updated_ms=?,edited_ms=?", []any{token, hint, at, at}, where, args, "UPDATE account_credentials SET password_digest=? WHERE uuid=?", []any{password})
}

func (Store) ValidEmail(value string) bool { return identifier.Email.MatchString(value) }
func (s Store) FactorByEmail(ctx context.Context, lower string) (string, string, string, string, string, error) {
	a, err := s.lookup(ctx, "c.email_lower=?", lower)
	return a.UUID, a.Email, a.EmailLower, a.Factor, a.Password, err
}
func (s Store) FactorSession(ctx context.Context, uuid, token string) (string, string, string, string, string, error) {
	a, err := s.BySession(ctx, uuid, token)
	return a.UUID, a.Email, a.EmailLower, a.Factor, a.Password, err
}
func (s Store) EnrollFactor(ctx context.Context, uuid, token, method string, at int64) error {
	if method != "email" && method != "totp" {
		return errors.New("unknown authentication method")
	}
	return s.change(ctx, "edited_ms=?", []any{at}, `uuid=? AND token=? AND NOT EXISTS(SELECT 1 FROM account_credentials c WHERE c.uuid=accounts.uuid AND c.authenticator_type IN ('email','totp'))`, []any{uuid, token},
		`INSERT INTO account_credentials (authenticator_type,uuid) VALUES(?,?) ON CONFLICT(uuid) DO UPDATE SET authenticator_type=excluded.authenticator_type`, []any{method})
}
func (s Store) FinishTOTPLogin(ctx context.Context, uuid, token string, recovered bool, at int64) error {
	where := `uuid=? AND token=? AND EXISTS(SELECT 1 FROM account_credentials c WHERE c.uuid=accounts.uuid AND c.authenticator_type='totp')`
	update := ""
	if recovered {
		update = "UPDATE account_credentials SET authenticator_type='none' WHERE uuid=?"
	}
	return s.change(ctx, "edited_ms=?", []any{at}, where, []any{uuid, token}, update, nil)
}
func (s Store) DisableFactor(ctx context.Context, uuid, token, password, method string, at int64) error {
	return s.change(ctx, "edited_ms=?", []any{at}, `uuid=? AND token=? AND EXISTS(SELECT 1 FROM account_credentials c WHERE c.uuid=accounts.uuid AND c.password_digest=? AND c.authenticator_type=?)`,
		[]any{uuid, token, password, method}, "UPDATE account_credentials SET authenticator_type='none' WHERE uuid=?", nil)
}
func (s Store) SetRoles(ctx context.Context, subject api.Subject, roles []string, at int64) error {
	col, arg := subjectColumn(subject)
	if col == "" {
		return missingAccount{}
	}
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	var id string
	err = run.QueryRowContext(ctx, "UPDATE accounts SET roles_form=?,edited_ms=? WHERE "+col+"=? RETURNING uuid", roleForm(roles), at, arg).Scan(&id)
	if err != nil {
		return normalizeMissing(err)
	}
	if _, err := run.ExecContext(ctx, "DELETE FROM account_role WHERE account_key=?", id); err != nil {
		return err
	}
	return insertRoles(ctx, run, id, roles)

}

type lockFailure string

func (e lockFailure) AccountLockReason() string { return string(e) }
func (e lockFailure) Error() string {
	if e == "user" {
		return "account UID missing"
	}
	return "invalid account session"
}
func (e lockFailure) Is(target error) bool {
	var other interface{ AccountLockReason() string }
	return errors.As(target, &other) && other.AccountLockReason() == string(e)
}
func (s Store) locked(ctx context.Context) (Runner, error) {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return nil, err
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	_, err = run.ExecContext(ctx, "UPDATE accounts SET uuid=uuid WHERE 0")
	return run, err
}
func (s Store) LockSession(ctx context.Context, uuid, token string) (int64, func() error, error) {
	run, err := s.locked(ctx)
	if err != nil {
		return 0, nil, err
	}
	var uid int64
	var saved sql.NullString
	err = run.QueryRowContext(ctx, "SELECT coalesce(uid,0),token FROM accounts WHERE uuid=?", uuid).Scan(&uid, &saved)
	if errors.Is(err, sql.ErrNoRows) || err == nil && uid == 0 {
		return 0, nil, lockFailure("user")
	}
	if err != nil {
		return 0, nil, err
	}
	if token == "" || !saved.Valid || saved.String != token {
		return 0, nil, lockFailure("session")
	}
	return uid, func() error { return s.Boundary.RequireJoined(ctx) }, nil
}
func (s Store) LockIssuer(ctx context.Context, uid int64, token string) (string, int64, func() error, error) {
	run, err := s.locked(ctx)
	if err != nil {
		return "", 0, nil, err
	}
	var uuid string
	var created int64
	err = run.QueryRowContext(ctx, "SELECT uuid,coalesce(created_ms,0) FROM accounts WHERE uid=? AND token=?", uid, token).Scan(&uuid, &created)
	if err != nil {
		return "", 0, nil, normalizeMissing(err)
	}
	return uuid, created, func() error { return s.Boundary.RequireJoined(ctx) }, nil
}
func (s Store) RotateHints(ctx context.Context, newHint func() string) (int64, error) {
	return s.RotateHintsWith(ctx, func() (string, error) { return newHint(), nil }, nil)
}
func (s Store) RotateHintsWith(ctx context.Context, gen func() (string, error), wall clock.Source) (int64, error) {
	var changed int64
	err := s.Transactions.Within(ctx, func(tx context.Context) error {
		run, err := s.locked(tx)
		if err != nil {
			return err
		}
		changed = 0
		var after int64
		for {
			rows, err := run.QueryContext(tx, "SELECT rowid FROM accounts WHERE rowid>? ORDER BY rowid LIMIT 200", after)
			if err != nil {
				return err
			}
			var ids []int64
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				return nil
			}
			for _, id := range ids {
				hint, err := gen()
				if err != nil {
					return err
				}
				at := clock.Now(wall).UnixMilli()
				res, err := run.ExecContext(tx, "UPDATE accounts SET bootstrap_hint=?,edited_ms=? WHERE rowid=? AND (bootstrap_hint IS NOT ? OR edited_ms IS NOT ?)", hint, at, id, hint, at)
				if err != nil {
					return err
				}
				n, err := res.RowsAffected()
				if err != nil {
					return err
				}
				changed += n
			}
			after = ids[len(ids)-1]
		}
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
}

func roleForm(roles []string) string {
	if roles == nil {
		return "null"
	}
	return "array"
}
func insertRoles(ctx context.Context, run Runner, uuid string, roles []string) error {
	if len(roles) == 0 {
		return nil
	}
	data, err := json.Marshal(roles)
	if err != nil {
		return err
	}
	_, err = run.ExecContext(ctx, `INSERT INTO account_role(account_key,role_key,ordinal) SELECT ?,value,key FROM json_each(?)`, uuid, string(data))
	return err
}
