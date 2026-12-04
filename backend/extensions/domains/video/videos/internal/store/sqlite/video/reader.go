// Package video implements the projections that serve the video HTTP routes.
package video

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/publication"
)

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}
type Rules interface {
	ForHint(context.Context, int64, string) (RuleSet, error)
	CompileContentText(RuleSet) (func(*string, *string) (bool, error), error)
}
type Reader struct {
	DB       publication.Database
	Tx       transaction.Transactor
	Boundary interface {
		View(context.Context) (transaction.View, error)
	}
	Rules                                                 Rules
	DetailSource, AuthorSource, TagSource, IncomingSource string
}

var identifier = regexp.MustCompile("^[a-z][a-z0-9_]*$")

func Export(name string) (string, error) {
	if !identifier.MatchString(name) {
		return "", errors.New("invalid video projection name")
	}
	return `"` + name + `"`, nil
}

type record = map[string]any

func decode(raw []byte) (record, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var row record
	err := d.Decode(&row)
	return row, err
}
func selectFields(src record, fields string) record {
	row := record{}
	for _, field := range strings.Fields(fields) {
		if v, ok := src[field]; ok {
			row[field] = v
		}
	}
	return row
}

type invalid struct{}

func (invalid) MarshalJSON() ([]byte, error) { return nil, errors.New("invalid stored video JSON") }
func project(raw []byte, markers []byte, fields string) (record, error) {
	row, err := decode(raw)
	if err != nil {
		return nil, err
	}
	result := selectFields(row, fields)
	if len(markers) > 2 {
		var bad map[string]json.RawMessage
		if err = json.Unmarshal(markers, &bad); err != nil {
			return nil, err
		}
		for k := range result {
			if _, found := bad[k]; found {
				result[k] = invalid{}
			}
		}
	}
	return result, nil
}

const card = "_id videoId title image uploadDate watchedCount uploaderId duration description"
const numericVideo = "json_type(v.doc_json,'$.videoId') IN ('integer','real')"
const videoID = "json_extract(v.doc_json,'$.videoId')"
const uploaderUID = "CASE WHEN json_type(v.doc_json,'$.uploaderId') IN ('integer','real') THEN json_extract(v.doc_json,'$.uploaderId') END"
const uploaderUUID = "json_extract(v.doc_json,'$.uploaderUUID')"

func (r Reader) ExistsResult(ctx context.Context, id int64) (bool, error) {
	db, err := r.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var n int
	err = db.QueryRowContext(ctx, "SELECT count(*) FROM (SELECT 1 FROM videos v WHERE v.pending_review=0 AND "+numericVideo+" AND "+videoID+"=? LIMIT 2)", id).Scan(&n)
	return n == 1, err
}
func each(ctx context.Context, db publication.Runner, q string, args []any, fn func(*sql.Rows) (record, error)) ([]record, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []record{}
	for rows.Next() {
		v, err := fn(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
func (r Reader) ByAuthor(ctx context.Context, uid int64) ([]record, error) {
	db, err := r.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	return each(ctx, db, "SELECT d.document,v.invalid_feed_fields FROM videos v JOIN video_publication_documents d USING(kvid) WHERE v.pending_review=0 AND "+uploaderUID+"=? ORDER BY compat_ordinal", []any{uid}, func(rows *sql.Rows) (record, error) {
		var raw, bad []byte
		if e := rows.Scan(&raw, &bad); e != nil {
			return nil, e
		}
		return project(raw, bad, card+" videoPart editDateTime")
	})
}
func (r Reader) ByKeywords(ctx context.Context, ids []int64) ([]record, error) {
	db, err := r.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	query := `WITH candidates AS (SELECT value AS id,min(key) AS pos FROM json_each(?) GROUP BY value), selected AS
 (SELECT c.pos,v.doc_json,v.invalid_feed_fields,` + uploaderUUID + ` AS author,row_number() OVER(PARTITION BY c.id ORDER BY v.compat_ordinal) AS n
 FROM candidates c JOIN videos v ON v.pending_review=0 AND ` + numericVideo + " AND " + videoID + `=c.id)
 SELECT s.doc_json,s.invalid_feed_fields,p.doc_json FROM selected s JOIN ` + r.DetailSource + ` p ON p.uuid IS s.author WHERE s.n=1 ORDER BY s.pos`
	return each(ctx, db, query, []any{string(keys)}, func(rows *sql.Rows) (record, error) {
		var raw, bad, author []byte
		if err := rows.Scan(&raw, &bad, &author); err != nil {
			return nil, err
		}
		row, err := project(raw, bad, card)
		if err != nil {
			return nil, err
		}
		delete(row, "_id")
		p, err := decode(author)
		if name, ok := p["username"]; ok {
			row["uploader"] = name
		}
		return row, err
	})
}
func virtual(row record, paths []string) {
	for _, path := range paths {
		var node any = row
		if path != "$" {
			path = strings.TrimPrefix(path, "$.")
			path = strings.NewReplacer("[", ".", "]", "").Replace(path)
			for _, seg := range strings.Split(path, ".") {
				switch n := node.(type) {
				case map[string]any:
					node = n[seg]
				case []any:
					var pos int
					if _, err := fmt.Sscan(seg, &pos); err != nil || pos < 0 || pos >= len(n) {
						node = nil
					} else {
						node = n[pos]
					}
				default:
					node = nil
				}
			}
		}
		if m, ok := node.(map[string]any); ok && m["id"] == nil {
			if id, exists := m["_id"]; exists {
				m["id"] = id
			}
		}
	}
}
func (r Reader) ByTags(ctx context.Context, ids []float64) ([]record, error) {
	db, err := r.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []record{}, nil
	}
	keys, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	q := `SELECT d.document,v.invalid_feed_fields,m.typed_ids,(SELECT p.payload FROM ` + r.TagSource + " p WHERE p.uid IS " + uploaderUID + ` LIMIT 1)
 FROM videos v JOIN video_versions m USING(kvid) JOIN video_publication_documents d USING(kvid) WHERE v.pending_review=0 AND NOT EXISTS (SELECT 1 FROM json_each(?) f WHERE NOT EXISTS
 (SELECT 1 FROM json_each(d.document,'$.videoTagList') t WHERE t.type='object' AND json_type(t.value,'$.tagId') IN ('integer','real') AND json_extract(t.value,'$.tagId')=f.value)) ORDER BY v.compat_ordinal`
	return each(ctx, db, q, []any{string(keys)}, func(rows *sql.Rows) (record, error) {
		var raw, bad, paths, author []byte
		if err := rows.Scan(&raw, &bad, &paths, &author); err != nil {
			return nil, err
		}
		row, err := project(raw, bad, card+" videoPart editDateTime videoCategory copyright videoTagList")
		if err != nil {
			return nil, err
		}
		var aliases []string
		if err = json.Unmarshal(paths, &aliases); err != nil {
			return nil, err
		}
		virtual(row, aliases)
		row["uploaderInfo"] = nil
		if author != nil {
			p, err := decode(author)
			if err != nil {
				return nil, err
			}

			row["uploaderInfo"] = p
		}
		return row, nil
	})
}
