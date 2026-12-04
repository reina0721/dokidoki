package assetuses

import (
	"context"
	"database/sql"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"strconv"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Reader struct{ DB Database }

func Schema() []string {
	return []string{`CREATE TABLE video_archives(kvid INTEGER PRIMARY KEY, archived_ms INTEGER NOT NULL, doc_json TEXT NOT NULL CHECK(json_valid(doc_json) AND json_type(doc_json)='object')) STRICT`}
}
func (r Reader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		db, err := r.DB.Runner(ctx)
		if err != nil {
			return err
		}
		// Each part arrives as its own row, including the original zero-based array index.
		rows, err := db.QueryContext(ctx, `WITH records AS (SELECT 0 AS archive,kvid,doc_json FROM videos UNION ALL SELECT 1,kvid,doc_json FROM video_archives)
 SELECT kvid,doc_json->>'$.image',p.key,p.value->>'$.link' FROM records
 LEFT JOIN json_each(CASE WHEN json_type(doc_json,'$.videoPart')='array' THEN doc_json->'$.videoPart' ELSE '[]' END) AS p
 ORDER BY archive,kvid,p.key`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var kvid int64
			var image, link sql.NullString
			var pos sql.NullInt64
			if err := rows.Scan(&kvid, &image, &pos, &link); err != nil {
				return err
			}
			entity := "video/" + strconv.FormatInt(kvid, 10)
			if image.String != "" && (!pos.Valid || pos.Int64 == 0) {
				if err := emit(media.Use{Entity: entity, Slot: "cover", Fingerprint: media.Fingerprint(image.String)}); err != nil {
					return err
				}
			}
			if pos.Valid && link.String != "" {
				if err := emit(media.Use{Entity: entity, Slot: "part/" + strconv.FormatInt(pos.Int64, 10), Fingerprint: media.Fingerprint(link.String)}); err != nil {
					return err
				}
			}
		}
		return rows.Err()
	})
}
