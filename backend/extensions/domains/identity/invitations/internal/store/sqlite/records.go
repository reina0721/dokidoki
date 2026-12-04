// Package sqlite persists invitation codes and their assignment in the selected file.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Store struct{ DB Database }

func Schema() []string {
	return []string{
		`CREATE TABLE invitations (
		row_id INTEGER PRIMARY KEY,
		wire_id TEXT DEFAULT ('"' || lower(hex(randomblob(12))) || '"') CHECK(wire_id IS NULL OR json_valid(wire_id)),
		code_json TEXT CHECK(code_json IS NULL OR json_valid(code_json)),
		code TEXT GENERATED ALWAYS AS (CASE WHEN json_type(code_json)='text' THEN json_extract(code_json,'$') END) STORED,
		version INTEGER, creator_uuid TEXT, creator_uid INTEGER, generated_ms INTEGER,
		pending INTEGER, disabled INTEGER, assignee_uid INTEGER, assignee_uuid TEXT,
		used_ms INTEGER, created_ms INTEGER, edited_ms INTEGER
	) STRICT`,
		`CREATE UNIQUE INDEX invitations_code ON invitations(code)`,
		`CREATE UNIQUE INDEX invitations_legacy_key ON invitations(coalesce(json(code_json),'null')) WHERE code IS NULL`,
		`CREATE INDEX invitations_issuer_time ON invitations(creator_uid,generated_ms)`,
		`CREATE INDEX invitations_assignee ON invitations(assignee_uuid,row_id)`,
		`CREATE VIEW invitation_profile_links_v1 AS SELECT assignee_uuid,code_json FROM invitations`,
	}
}

func (s Store) Invitation(ctx context.Context, code string) (api.Invitation, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return api.Invitation{}, err
	}
	var inv api.Invitation
	err = run.QueryRowContext(ctx, `SELECT coalesce(version,0),coalesce(creator_uuid,''),coalesce(creator_uid,0),code,coalesce(generated_ms,0),coalesce(pending,0),coalesce(disabled,0),assignee_uid,coalesce(assignee_uuid,''),used_ms,coalesce(created_ms,0),coalesce(edited_ms,0) FROM invitations WHERE code=?`, code).Scan(&inv.Version, &inv.CreatorUUID, &inv.CreatorUID, &inv.Code, &inv.Generated, &inv.Pending, &inv.Disabled, &inv.Assignee, &inv.AssigneeUUID, &inv.Used, &inv.Created, &inv.Edited)
	if errors.Is(err, sql.ErrNoRows) {
		return api.Invitation{}, api.ErrNotFound
	}
	return inv, err
}

func (s Store) MyInvitations(ctx context.Context, uid int64) ([]api.InvitationListItem, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := run.QueryContext(ctx, `SELECT wire_id,creator_uid,code_json,coalesce(generated_ms,0),coalesce(pending,0),assignee_uid,used_ms FROM invitations WHERE creator_uid=? ORDER BY row_id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []api.InvitationListItem{}
	for rows.Next() {
		var item api.InvitationListItem
		var code []byte
		if err := rows.Scan(&item.ID, &item.CreatorUID, &code, &item.Generated, &item.Pending, &item.Assignee, &item.Used); err != nil {
			return nil, err
		}
		if code != nil {
			if err := json.Unmarshal(code, &item.Code); err != nil {
				return nil, err
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s Store) IssuedSince(ctx context.Context, uid, cutoff int64) (bool, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var recent bool
	err = run.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM invitations WHERE creator_uid=? AND generated_ms>?)`, uid, cutoff).Scan(&recent)
	return recent, err
}
func (s Store) InsertInvitation(ctx context.Context, v api.Invitation) error {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	var assigneeUUID *string
	if v.AssigneeUUID != "" {
		assigneeUUID = &v.AssigneeUUID
	}
	_, err = run.ExecContext(ctx, `INSERT INTO invitations(version,creator_uuid,creator_uid,code_json,generated_ms,pending,disabled,assignee_uid,assignee_uuid,used_ms,created_ms,edited_ms) VALUES(?,?,?,json_quote(?),?,?,?,?,?,?,?,?)`, v.Version, v.CreatorUUID, v.CreatorUID, v.Code, v.Generated, v.Pending, v.Disabled, v.Assignee, assigneeUUID, v.Used, v.Created, v.Edited)
	var e *sqlite.Error
	if errors.As(err, &e) && e.Code() == lib.SQLITE_CONSTRAINT_UNIQUE {
		return errors.Join(api.ErrCodeTaken, err)
	}
	return err
}

func (s Store) Claim(ctx context.Context, code string, uid int64, uuid string, at int64) (bool, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	if _, ok := run.(*sql.Tx); !ok {
		return false, errors.New("invitation claim requires an active transaction")
	}
	res, err := run.ExecContext(ctx, `UPDATE invitations SET assignee_uid=?,assignee_uuid=?,used_ms=?,edited_ms=? WHERE code=? AND disabled=0 AND assignee_uid IS NULL`, uid, uuid, at, at, code)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s Store) ProfileInvitationCodes(ctx context.Context, uuids []string) (map[string][]json.RawMessage, error) {
	result := make(map[string][]json.RawMessage)
	if len(uuids) == 0 {
		return result, nil
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := json.Marshal(uuids)
	if err != nil {
		return nil, err
	}
	rows, err := run.QueryContext(ctx, `SELECT assignee_uuid,code_json FROM invitations WHERE assignee_uuid IN (SELECT value FROM json_each(?)) ORDER BY assignee_uuid,row_id`, string(keys))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var uuid string
		var code []byte
		if err := rows.Scan(&uuid, &code); err != nil {
			return nil, err
		}
		result[uuid] = append(result[uuid], code)
	}
	return result, rows.Err()
}

func (Store) ProfileInvitationSourceV1() string { return "invitation_profile_links_v1" }
