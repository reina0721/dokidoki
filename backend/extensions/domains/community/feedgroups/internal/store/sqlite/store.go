// Package sqlite stores the ordered members of a feed group separately from
// its document projection. Imported missing, null and extra fields survive edits.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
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
type Store struct {
	DB           Database
	Transactions transaction.Transactor
	Boundary     Joined
}

func Schema() []string {
	return []string{
		`CREATE TABLE feed_groups(row_id INTEGER PRIMARY KEY,wire_id TEXT NOT NULL UNIQUE DEFAULT(json_quote(lower(hex(randomblob(12))))) CHECK(json_valid(wire_id)),
 doc_json TEXT NOT NULL CHECK(json_valid(doc_json) AND json_type(doc_json)='object'),members_form TEXT NOT NULL DEFAULT 'missing' CHECK(members_form IN('array','null','missing','legacy')),
 group_uuid TEXT GENERATED ALWAYS AS (json_extract(doc_json,'$.feedGroupUuid')) STORED,
 owner_uuid TEXT GENERATED ALWAYS AS (json_extract(doc_json,'$.feedGroupCreatorUuid')) STORED,
 custom_cover TEXT GENERATED ALWAYS AS (CASE WHEN json_type(doc_json,'$.customCover')='text' THEN json_extract(doc_json,'$.customCover') END) STORED) STRICT`,
		`CREATE INDEX feed_groups_owner ON feed_groups(owner_uuid,group_uuid)`,
		`CREATE INDEX feed_groups_id ON feed_groups(group_uuid)`,
		`CREATE TABLE feed_group_members(group_row INTEGER NOT NULL REFERENCES feed_groups(row_id) ON DELETE CASCADE,
 ordinal INTEGER NOT NULL CHECK(ordinal>=0), uuid TEXT NOT NULL, PRIMARY KEY(group_row,ordinal)) STRICT`,
	}
}
func (s Store) WriteGroups(ctx context.Context, action func(context.Context) error) error {
	return s.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Boundary.RequireJoined(tx); err != nil {
			return err
		}
		r, err := s.DB.Runner(tx)
		if err != nil {
			return err
		}
		// UID resolution and ownership checks must use the same writer snapshot.
		if _, err = r.ExecContext(tx, "UPDATE feed_groups SET doc_json=doc_json WHERE 0"); err != nil {
			return err
		}
		return action(tx)
	})
}

const membersColumn = `CASE g.members_form WHEN 'array' THEN
 (SELECT json_group_array(uuid ORDER BY ordinal) FROM feed_group_members edge WHERE edge.group_row=g.row_id)
 WHEN 'null' THEN 'null' WHEN 'legacy' THEN g.doc_json->'$.uuidList' END`
const columns = "g.wire_id,g.doc_json," + membersColumn

type scanner interface{ Scan(...any) error }

func readGroup(row scanner, listed bool) (*api.Group, error) {
	var id, doc string
	var member *string
	if err := row.Scan(&id, &doc, &member); err != nil {
		return nil, missing(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(doc), &fields); err != nil {
		return nil, err
	}
	g := api.Group{ID: json.RawMessage(id), UUID: fields["feedGroupUuid"], Owner: fields["feedGroupCreatorUuid"], Name: fields["feedGroupName"], Cover: fields["customCover"], Edited: fields["editDateTime"], Created: fields["createDateTime"]}
	if member != nil {
		g.Members = json.RawMessage(*member)
	} else if listed {
		g.Members = json.RawMessage("[]")
	}
	if !listed {
		g.Revision = fields["__v"]
		g.Updated = fields["isUpdatedAfterReview"]
		for _, name := range []string{"_id", "__v", "feedGroupUuid", "feedGroupCreatorUuid", "feedGroupName", "uuidList", "customCover", "editDateTime", "createDateTime", "isUpdatedAfterReview"} {
			delete(fields, name)
		}
		g.Extra = fields
	}
	return &g, nil
}
func missing(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return api.ErrMissing
	}
	return e
}
func (s Store) Groups(ctx context.Context, owner string) ([]api.Group, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.QueryContext(ctx, "SELECT "+columns+" FROM feed_groups g WHERE owner_uuid=? ORDER BY row_id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []api.Group{}
	for rows.Next() {
		g, err := readGroup(rows, true)
		if err != nil {
			return nil, err
		}
		result = append(result, *g)
	}
	return result, rows.Err()
}
func (s Store) OwnedMembers(ctx context.Context, owner, group string) ([]string, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	var members *string
	err = r.QueryRowContext(ctx, "SELECT "+membersColumn+" FROM feed_groups g WHERE owner_uuid=? AND group_uuid=? ORDER BY row_id LIMIT 1", owner, group).Scan(&members)
	if err != nil {
		return nil, missing(err)
	}
	if members == nil {
		return nil, nil
	}
	var data []string
	err = json.Unmarshal([]byte(*members), &data)
	return data, err
}
func (s Store) GroupAuthors(ctx context.Context, owner, group string) ([]string, error) {
	names, err := s.OwnedMembers(ctx, owner, group)
	if err == nil && names == nil {
		return nil, api.ErrMissing
	}
	return names, err
}
func (s Store) InsertGroup(ctx context.Context, owner, id, name, cover string, names []string, now int64) error {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	var key int64
	err = r.QueryRowContext(ctx, `INSERT INTO feed_groups(doc_json,members_form) VALUES(json_object('feedGroupCreatorUuid',?,'feedGroupUuid',?,'feedGroupName',?,'customCover',?,
 'isUpdatedAfterReview',json('true'),'editDateTime',?,'createDateTime',?,'__v',0),'array') RETURNING row_id`, owner, id, name, cover, now, now).Scan(&key)
	if err != nil {
		return err
	}
	return insertMembers(ctx, r, key, names)
}
func insertMembers(ctx context.Context, r Runner, key int64, names []string) error {
	if len(names) == 0 {
		return nil
	}
	raw, err := json.Marshal(names)
	if err != nil {
		return err
	}
	_, err = r.ExecContext(ctx, `INSERT INTO feed_group_members(group_row,ordinal,uuid) SELECT ?,key,value FROM json_each(?)`, key, string(raw))
	return err
}
func (s Store) ReplaceMembers(ctx context.Context, owner, id string, names []string, now int64) (*api.Group, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	var key int64
	err = r.QueryRowContext(ctx, `UPDATE feed_groups SET doc_json=json_set(json_remove(doc_json,'$.uuidList'),'$.editDateTime',?),members_form='array'
 WHERE row_id=(SELECT min(row_id) FROM feed_groups WHERE owner_uuid=? AND group_uuid=?) RETURNING row_id`, now, owner, id).Scan(&key)
	if err != nil {
		return nil, missing(err)
	}
	if _, err = r.ExecContext(ctx, "DELETE FROM feed_group_members WHERE group_row=?", key); err != nil {
		return nil, err
	}
	if err := insertMembers(ctx, r, key, names); err != nil {
		return nil, err
	}
	return readGroup(r.QueryRowContext(ctx, "SELECT "+columns+" FROM feed_groups g WHERE row_id=?", key), false)
}
func (s Store) EditGroup(ctx context.Context, owner, id, name, cover string, now int64) (*api.Group, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	var key int64
	err = r.QueryRowContext(ctx, `UPDATE feed_groups SET doc_json=json_set(doc_json,'$.feedGroupName',?,'$.customCover',?,'$.isUpdatedAfterReview',json('true'),'$.editDateTime',?)
 WHERE row_id=(SELECT min(row_id) FROM feed_groups WHERE owner_uuid=? AND group_uuid=?) RETURNING row_id`, name, cover, now, owner, id).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		digest := naturalkey.Digest12("feed-group", id)
		// A deterministic wire ID serializes claims without imposing a new unique
		// constraint on imported, already duplicated group identifiers.
		err = r.QueryRowContext(ctx, `INSERT INTO feed_groups(wire_id,doc_json,members_form)
 SELECT json_quote(?),json_object('feedGroupCreatorUuid',?,'feedGroupUuid',?,'feedGroupName',?,'customCover',?,'isUpdatedAfterReview',json('true'),'editDateTime',?,'createDateTime',?,'__v',0),'array'
 WHERE NOT EXISTS(SELECT 1 FROM feed_groups WHERE group_uuid=?) RETURNING row_id`, hex.EncodeToString(digest[:]), owner, id, name, cover, now, now, id).Scan(&key)
	}
	if err != nil {
		return nil, missing(err)
	}
	return readGroup(r.QueryRowContext(ctx, "SELECT "+columns+" FROM feed_groups g WHERE row_id=?", key), false)
}
func (s Store) DeleteGroup(ctx context.Context, id string, owner *string) (string, bool, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return "", false, err
	}
	var old string
	err = r.QueryRowContext(ctx, `DELETE FROM feed_groups WHERE row_id=(SELECT min(row_id) FROM feed_groups WHERE group_uuid=? AND (? IS NULL OR owner_uuid=?)) RETURNING coalesce(owner_uuid,'')`, id, owner, owner).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return old, err == nil, err
}
func (s Store) ApproveGroup(ctx context.Context, id string, now int64) (bool, bool, error) {
	r, err := s.DB.Runner(ctx)
	if err != nil {
		return false, false, err
	}
	res, err := r.ExecContext(ctx, `UPDATE feed_groups SET doc_json=json_set(doc_json,'$.isUpdatedAfterReview',json('false'),'$.editDateTime',?)
 WHERE row_id=(SELECT min(row_id) FROM feed_groups WHERE group_uuid=?) AND
 (json_type(doc_json,'$.isUpdatedAfterReview') IS NOT 'false' OR json_extract(doc_json,'$.editDateTime') IS NOT ?)`, now, id, now)
	if err != nil {
		return false, false, err
	}
	n, err := res.RowsAffected()
	return err == nil, n > 0, err
}
func (s Store) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		r, err := s.DB.Runner(ctx)
		if err != nil {
			return err
		}
		rows, err := r.QueryContext(ctx, "SELECT coalesce(group_uuid,''),custom_cover FROM feed_groups WHERE custom_cover<>'' ORDER BY row_id")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, cover string
			if err := rows.Scan(&id, &cover); err != nil {
				return err
			}
			if err := emit(media.Use{Entity: "group/" + id, Slot: "cover", Fingerprint: media.Fingerprint(cover)}); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}
