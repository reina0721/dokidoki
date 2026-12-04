package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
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
	Database     Database
	Transactions transaction.Transactor
	Boundary     Joined
}

func integer(v int64) json.RawMessage { return json.RawMessage(strconv.FormatInt(v, 10)) }

func text(s string) json.RawMessage {
	// Every Go string is JSON encodable, including an empty string.
	raw, _ := json.Marshal(s)
	return raw
}

func option(v api.OptionalText) json.RawMessage {
	if !v.Present {
		return nil
	}
	if v.Value == nil {
		return json.RawMessage("null")
	}
	return text(*v.Value)
}

func nullableJSON(raw json.RawMessage) sql.NullString {
	return sql.NullString{String: string(raw), Valid: raw != nil}
}

func (s Store) Save(ctx context.Context, in api.NewFolder) (*api.Folder, error) {
	// Allocate the legacy 24-hex-character public scalar once, before any
	// transaction retry. Its first four bytes encode creation time in seconds.
	var key [12]byte
	binary.BigEndian.PutUint32(key[:4], uint32(time.Now().Unix()))
	if _, err := rand.Read(key[4:]); err != nil {
		return nil, err
	}
	visibility := float64(-1)
	if in.Visibility != nil {
		visibility = *in.Visibility
	}
	visible, err := json.Marshal(visibility)
	if err != nil {
		return nil, err
	}
	at := integer(in.At)
	folder := api.Folder{ID: text(hex.EncodeToString(key[:])), Revision: integer(0), Creator: integer(in.Creator), Editors: json.RawMessage("[]"),
		Title: text(in.Title), Bio: option(in.Bio), Cover: option(in.Cover), Visibility: visible, Opened: at, Created: at, Edited: at}
	var id int64
	err = s.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Boundary.RequireJoined(tx); err != nil {
			return err
		}
		db, err := s.Database.Runner(tx)
		if err != nil {
			return err
		}
		// A restored sequence can be absent, behind its highest folder, or
		// ahead after a deletion. Read the table maximum within the first write.
		err = db.QueryRowContext(tx, `INSERT INTO favorites_sequence(singleton,value)
			VALUES(1, max(0,coalesce((SELECT max(favorites_id) FROM favorites),0))+1)
			ON CONFLICT(singleton) DO UPDATE SET value=max(favorites_sequence.value,coalesce((SELECT max(favorites_id) FROM favorites),0))+1
			RETURNING value`).Scan(&id)
		if err != nil {
			return err
		}
		_, err = db.ExecContext(tx, `INSERT INTO favorites(wire_id, favorites_id, creator, title,
			bio_json, cover_json, visibility, opened_at, created_at, edited_at, revision, editors_state)
			VALUES(?,?,?,?,?,?,?,?,?,?,0,'array')`, string(folder.ID), id, in.Creator, in.Title,
			nullableJSON(folder.Bio), nullableJSON(folder.Cover), string(visible), in.At, in.At, in.At)
		return err
	})
	if err != nil {
		return nil, err
	}
	folder.Number = integer(id)
	return &folder, nil
}

// The ordered subquery composes the editor array from its individual stored
// JSON values without converting legacy integers through float64.
const listFolders = `SELECT wire_id, favorites_id, number_null, title, title_null, bio_json, cover_json,
	visibility, visibility_null, opened_at, opened_null,
	CASE editors_state WHEN 'null' THEN 'null' WHEN 'array' THEN
		'[' || coalesce((SELECT group_concat(e.editor_json, ',' ORDER BY e.ordinal)
			FROM favorites_editors AS e WHERE e.folder_row=f.row_id), '') || ']'
	END
	FROM favorites AS f WHERE creator=? ORDER BY f.row_id`

func missingOrNull(explicitNull bool) json.RawMessage {
	if explicitNull {
		return json.RawMessage("null")
	}
	return nil
}

func (s Store) Folders(ctx context.Context, owner int64) ([]api.Folder, error) {
	db, err := s.Database.Runner(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, listFolders, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []api.Folder{}
	for rows.Next() {
		var id string
		var number, opened sql.NullInt64
		var title, bio, cover, editors sql.NullString
		var visible sql.NullString
		var numberNull, titleNull, visibleNull, openedNull bool
		if err := rows.Scan(&id, &number, &numberNull, &title, &titleNull, &bio, &cover, &visible, &visibleNull, &opened, &openedNull, &editors); err != nil {
			return nil, err
		}
		folder := api.Folder{ID: json.RawMessage(id), Creator: integer(owner),
			Number: missingOrNull(numberNull), Title: missingOrNull(titleNull), Visibility: missingOrNull(visibleNull), Opened: missingOrNull(openedNull)}
		if number.Valid {
			folder.Number = integer(number.Int64)
		}
		if opened.Valid {
			folder.Opened = integer(opened.Int64)
		}
		if title.Valid {
			folder.Title = text(title.String)
		}
		if bio.Valid {
			folder.Bio = json.RawMessage(bio.String)
		}
		if cover.Valid {
			folder.Cover = json.RawMessage(cover.String)
		}
		if editors.Valid {
			folder.Editors = json.RawMessage(editors.String)
		}
		if visible.Valid {
			folder.Visibility = json.RawMessage(visible.String)
		}
		out = append(out, folder)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
