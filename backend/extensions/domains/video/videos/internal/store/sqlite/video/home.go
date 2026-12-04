package video

import (
	"context"
	"database/sql"
	"encoding/json"
)

func (r Reader) Home(ctx context.Context, uid int64, hint string) ([]record, error) {
	var result []record
	err := r.Tx.Within(ctx, func(tx context.Context) error {
		facts, err := r.Rules.ForHint(tx, uid, hint)
		if err != nil {
			return err
		}
		db, err := r.DB.Runner(tx)
		if err != nil {
			return err
		}
		// Missing authors consume a slot in the first hundred. Take the window on
		// physical videos, then expand authors and sort the resulting joined rows.
		candidatesQuery := "SELECT v.kvid AS kvid FROM videos v WHERE v.pending_review=0 ORDER BY v.compat_ordinal LIMIT 100"
		var args []any
		var keys []int64
		if facts.Viewer != "" && len(facts.Authors)+len(facts.Tags)+len(facts.Expressions)+len(facts.Keywords) > 0 {
			match, err := r.Rules.CompileContentText(facts)
			if err != nil {
				return err
			}
			tags, err := json.Marshal(facts.Tags)
			if err != nil {
				return err
			}
			rows, err := db.QueryContext(tx, `SELECT v.kvid,CASE WHEN json_type(v.doc_json,'$.uploaderUUID')='text' THEN json_extract(v.doc_json,'$.uploaderUUID') END,
    CASE WHEN json_type(v.doc_json,'$.title')='text' THEN json_extract(v.doc_json,'$.title') END
    FROM videos v WHERE v.pending_review=0 AND NOT EXISTS(SELECT 1 FROM json_each(v.doc_json,'$.videoTagList') t JOIN json_each(?) f ON
    t.type='object' AND json_type(t.value,'$.tagId') IN ('integer','real') AND json_extract(t.value,'$.tagId')=f.value) ORDER BY v.compat_ordinal`, string(tags))
			if err != nil {
				return err
			}
			defer rows.Close()
			for len(keys) < 100 && rows.Next() {
				var k int64
				var a, text *string
				if err := rows.Scan(&k, &a, &text); err != nil {
					return err
				}
				allowed, err := match(a, text)
				if err != nil {
					return err
				}
				if allowed {
					keys = append(keys, k)
				}
			}
			if err = rows.Err(); err != nil {
				return err
			}
			if err = rows.Close(); err != nil {
				return err
			}
			candidatesQuery = "SELECT value AS kvid FROM json_each(?)"
			raw, _ := json.Marshal(keys)
			args = append(args, string(raw))
		}
		reverse := "0"
		if facts.Viewer != "" {
			reverse = "EXISTS(SELECT 1 FROM " + r.IncomingSource + " b WHERE b.owner_uuid IS " + uploaderUUID + " AND b.target_uuid=?)"
			args = append(args, facts.Viewer)
		}
		query := "WITH candidates AS MATERIALIZED (" + candidatesQuery + ") SELECT v.doc_json,v.invalid_feed_fields,p.doc_json," + reverse + " FROM candidates c JOIN videos v ON v.kvid=c.kvid JOIN " + r.DetailSource + " p ON p.uuid IS " + uploaderUUID + " JOIN video_feed_public_v1 f ON f.compat_ordinal=v.compat_ordinal ORDER BY f.upload_sort_kind DESC,f.upload_order DESC,v.compat_ordinal"
		result, err = each(tx, db, query, args, func(rows *sql.Rows) (record, error) {
			var raw, bad, author []byte
			var blocked bool
			if e := rows.Scan(&raw, &bad, &author, &blocked); e != nil {
				return nil, e
			}
			row, e := project(raw, bad, card+" editDateTime")
			if e != nil {
				return nil, e
			}
			p, e := decode(author)
			if e != nil {
				return nil, e
			}
			if u, ok := p["username"]; ok {
				row["uploader"] = u
			}
			if n, ok := p["userNickname"]; ok {
				row["uploaderNickname"] = n
			}
			if facts.Viewer != "" {
				row["isBlockedByOther"] = blocked
			}
			return row, nil
		})
		return err
	})
	return result, err
}
