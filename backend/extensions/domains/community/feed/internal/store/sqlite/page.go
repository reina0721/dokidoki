package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/source"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Reader struct {
	DB    Database
	Names source.Names
}

// Count reflects candidates before missing profiles are dropped. All branches
// run in one statement, including the count returned for an empty window.
const windowSQL = `
 WITH authors AS MATERIALIZED (SELECT DISTINCT value FROM json_each(?) WHERE type='text'),
 window AS MATERIALIZED (
   SELECT v.* FROM %[1]s v JOIN authors a ON v.uploader_uuid=a.value
   ORDER BY v.compat_ordinal LIMIT ? OFFSET ?
 ), cards AS (
   SELECT 1 AS present,w.*,p.username_json,p.nickname_json FROM window w
   JOIN %[2]s p ON p.uuid=w.uploader_uuid
 ), total AS (
   SELECT count(*) AS n FROM %[1]s v JOIN authors a ON v.uploader_uuid=a.value
 )
 SELECT total.n,c.present,c.id_json,c.description_json,c.duration_json,c.edited_json,c.image_json,c.title_json,
    c.uploaded_json,c.username_json,c.uploader_id_json,c.nickname_json,c.video_id_json,c.watched_json
 FROM total LEFT JOIN cards c ON true
 ORDER BY c.upload_sort_kind DESC,c.upload_order DESC,c.compat_ordinal ASC`

func (r Reader) Page(ctx context.Context, authors []string, page, size int64) (api.ContentPage, error) {
	skip, err := source.Offset(page, size)
	if err != nil {
		return api.ContentPage{}, err
	}
	raw, err := json.Marshal(authors)
	if err != nil {
		return api.ContentPage{}, err
	}
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return api.ContentPage{}, err
	}
	query := fmt.Sprintf(windowSQL, r.Names.Videos, r.Names.Profiles)
	rows, err := run.QueryContext(ctx, query, string(raw), size, skip)
	if err != nil {
		return api.ContentPage{}, err
	}
	defer rows.Close()
	out := api.ContentPage{Cards: []api.Card{}}
	for rows.Next() {
		var present sql.NullInt64
		var fields [12]sql.NullString
		err = rows.Scan(&out.Count, &present, &fields[0], &fields[1], &fields[2], &fields[3], &fields[4], &fields[5], &fields[6], &fields[7], &fields[8], &fields[9], &fields[10], &fields[11])
		if err != nil {
			return api.ContentPage{}, err
		}
		if !present.Valid {
			continue
		}
		out.Cards = append(out.Cards, api.Card{ID: value(fields[0]), Description: value(fields[1]), Duration: value(fields[2]), EditedAt: value(fields[3]), Image: value(fields[4]), Title: value(fields[5]), UploadedAt: value(fields[6]), Uploader: value(fields[7]), UploaderID: value(fields[8]), UploaderNickname: value(fields[9]), VideoID: value(fields[10]), WatchedCount: value(fields[11])})
	}
	if err := rows.Err(); err != nil {
		return api.ContentPage{}, err
	}
	return out, nil
}
func value(raw sql.NullString) json.Marshaler {
	if !raw.Valid {
		return nil
	}
	if raw.String == "" {
		return invalid{}
	}
	return json.RawMessage(raw.String)
}

type invalid struct{}

func (invalid) MarshalJSON() ([]byte, error) { return nil, errors.New("invalid stored feed field") }
