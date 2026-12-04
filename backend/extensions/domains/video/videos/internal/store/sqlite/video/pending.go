package video

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
)

func asID(v any) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		return x, nil
	case json.Number:
		return x.String(), nil
	case bool:
		return strconv.FormatBool(x), nil
	default:
		return nil, errors.New("invalid video identifier for pending projection")
	}
}
func (r Reader) PendingVideoList(ctx context.Context) ([]record, error) {
	db, err := r.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	q := "SELECT d.document,v.invalid_feed_fields,(SELECT p.doc_json FROM " + r.AuthorSource + " p WHERE p.uid IS " + uploaderUID + " LIMIT 1) FROM videos v JOIN video_publication_documents d USING(kvid) WHERE pending_review=1 ORDER BY json_extract(v.doc_json,'$.editDateTime') DESC, v.compat_ordinal"
	return each(ctx, db, q, nil, func(rows *sql.Rows) (record, error) {
		var raw, bad, author []byte
		if e := rows.Scan(&raw, &bad, &author); e != nil {
			return nil, e
		}
		row, e := project(raw, bad, card+" videoPart editDateTime")
		if e != nil {
			return nil, e
		}
		row["id"], e = asID(row["_id"])
		if e != nil {
			return nil, e
		}
		row["uploaderInfo"] = nil
		if author != nil {
			p, e := decode(author)
			if e != nil {
				return nil, e
			}
			delete(p, "_publicDetailRevision")
			p["id"], e = asID(p["_id"])
			if e != nil {
				return nil, e
			}
			row["uploaderInfo"] = p
			if n := p["userNickname"]; n != nil {
				row["uploader"] = n
			} else if n, ok := p["username"]; ok {
				row["uploader"] = n
			}
		}
		return row, nil
	})
}
