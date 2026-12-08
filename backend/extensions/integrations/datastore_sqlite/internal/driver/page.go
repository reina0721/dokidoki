package driver

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type selection struct {
	table   string
	source  string
	args    []any
	recheck string
}

func selectCandidates(meta *collectionMeta, filter datastore.Filter, nowMs int64) selection {
	p := compilePushdownWhereWithPK(filter, meta.PrimaryKey)
	from := " FROM " + quoteIdent(meta.TableName) + " WHERE (_expires_at IS NULL OR _expires_at > ?) AND (" + p.where + ")"
	return selection{table: quoteIdent(meta.TableName), source: from, args: append([]any{nowMs}, p.args...), recheck: p.recheck}
}

func countMatchingRows(ctx context.Context, q sqlExecQuerier, meta *collectionMeta, filter datastore.Filter, nowMs int64) (int64, error) {
	s := selectCandidates(meta, filter, nowMs)
	if s.recheck != "1" {
		expr := "COUNT(*)"
		if s.recheck != "" {
			expr = "CASE WHEN MAX(" + s.recheck + ") THEN -1 ELSE COUNT(*) END"
		}
		var count int64
		if err := q.QueryRowContext(ctx, "SELECT "+expr+s.source, s.args...).Scan(&count); err != nil {
			return 0, mapSQLiteErr(err)
		}
		if count >= 0 {
			return count, nil
		}
	}
	var count int64
	_, err := scanSelected(ctx, q, "SELECT _id, _doc"+s.source, s.args, filter, func(row storedRow) { count++ }, false)
	return count, err
}

func queryMatchingRows(ctx context.Context, q sqlExecQuerier, meta *collectionMeta, filter datastore.Filter, nowMs int64) ([]storedRow, error) {
	return queryPage(ctx, q, meta, filter, nowMs, datastore.FindOptions{})
}

func queryPage(ctx context.Context, q sqlExecQuerier, meta *collectionMeta, filter datastore.Filter, nowMs int64, opts datastore.FindOptions) ([]storedRow, error) {
	s := selectCandidates(meta, filter, nowMs)
	var matched []storedRow
	keep := func(row storedRow) { matched = append(matched, row) }
	if opts.Limit > 0 && opts.Skip <= 0 && len(opts.Sort) == 0 {
		// No earlier rows are skipped. Verify the bounded prefix directly,
		// then retry only if a residual predicate rejected a candidate.
		stmt := "SELECT _id, _doc" + s.source + " ORDER BY rowid LIMIT ?"
		retry, err := scanSelected(ctx, q, stmt, append(s.args, opts.Limit), filter, keep, true)
		if err != nil || !retry {
			return matched, err
		}
		matched = nil
	} else if opts.Limit > 0 || opts.Skip > 0 || len(opts.Sort) > 0 {
		stmt, args, err := s.pageSQL(opts)
		if err != nil {
			return nil, err
		}
		if stmt != "" {
			retry, err := scanSelected(ctx, q, stmt, args, filter, keep, true)
			if err != nil || !retry {
				return matched, err
			}
			matched = nil
		}
	}
	_, err := scanSelected(ctx, q, "SELECT _id, _doc"+s.source+" ORDER BY rowid", s.args, filter, keep, false)
	if err != nil {
		return nil, err
	}
	sortStoredRows(matched, opts.Sort)
	if opts.Skip > 0 {
		if opts.Skip >= int64(len(matched)) {
			return nil, nil
		}
		matched = matched[opts.Skip:]
	}
	if opts.Limit > 0 && opts.Limit < int64(len(matched)) {
		matched = matched[:opts.Limit]
	}
	return matched, nil
}

// pageSQL checks shape and reads the page in one SQLite snapshot. A NULL key
// signals an ambiguous comparison; the caller discards that page and rechecks
// all candidates before slicing. The physical primary key is never NULL.
func (s selection) pageSQL(opts datastore.FindOptions) (string, []any, error) {
	var checks, order []string
	columns := []string{"rowid AS _rowid"}
	if s.recheck != "" {
		columns = append(columns, "("+s.recheck+") AS _recheck")
		checks = append(checks, "MAX(_recheck)")
	}
	for i, sf := range opts.Sort {
		e, err := jsonExtractExpr(sf.Field)
		if err != nil {
			return "", nil, err
		}
		typ, err := jsonTypeExpr(sf.Field)
		if err != nil {
			return "", nil, err
		}
		// Missing and null compare alike. Arrays, objects, offset timestamps, and mixed scalar
		// types use datastore.CompareValues and its printable fallback.
		// Canonical UTC RFC3339 strings strip terminal 'Z' (and trailing fractional zeros) so
		// "2026-01-01T00:00:00Z" sorts strictly before "2026-01-01T00:00:00.5Z".
		valueCol, typeCol := "_v"+strconv.Itoa(i), "_k"+strconv.Itoa(i)
		normExpr := "CASE WHEN " + typ + "='text' AND (" + e + " GLOB '????-??-??T??:??:??Z' OR " + e + " GLOB '????-??-??T??:??:??.*Z') " +
			"THEN CASE WHEN length(" + e + ")=20 THEN substr(" + e + ",1,19) ELSE rtrim(rtrim(substr(" + e + ",1,length(" + e + ")-1),'0'),'.') END " +
			"ELSE " + e + " END"
		columns = append(columns, normExpr+" AS "+valueCol, typ+" AS "+typeCol)
		e, typ = valueCol, typeCol
		kind := "NULLIF(" + typ + ",'null')"
		offsetCheck := "(" + typ + "='text' AND (" + e + " GLOB '????-??-??T??:??:??*+??:??' OR " + e + " GLOB '????-??-??T??:??:??*-??:??'))"
		checks = append(checks,
			"COUNT(DISTINCT "+kind+") > 1",
			"MAX("+typ+" IN ('object','array') OR ("+typ+"='integer' AND typeof("+e+")='real') OR "+offsetCheck+")",
		)
		if sf.Desc {
			e += " DESC"
		} else {
			e += " ASC"
		}
		order = append(order, e)
	}
	if s.recheck == "1" {
		return "", nil, nil
	}
	order = append(order, "_rowid ASC")
	orderBy := " ORDER BY " + strings.Join(order, ", ")
	suffix := orderBy
	args := s.args
	if opts.Limit > 0 || opts.Skip > 0 {
		limit := opts.Limit
		if limit <= 0 {
			limit = -1
		}
		suffix += " LIMIT ?"
		args = append(args, limit)
		if opts.Skip > 0 {
			suffix += " OFFSET ?"
			args = append(args, opts.Skip)
		}
	}
	// Only row identifiers and comparison keys enter the temporary relation.
	// Full documents are fetched by rowid for the selected page only.
	cte := "WITH candidates AS MATERIALIZED (SELECT " + strings.Join(columns, ", ") + s.source + "), " +
		"page AS (SELECT _rowid, ROW_NUMBER() OVER () AS _ord FROM (SELECT _rowid FROM candidates" + suffix + ")) "
	if len(checks) == 0 {
		return cte + "SELECT src._id, src._doc FROM page CROSS JOIN " + s.table + " AS src ON src.rowid=page._rowid ORDER BY page._ord ASC", args, nil
	}
	probe := "SELECT 0 AS _ord, NULL AS _id, NULL AS _doc WHERE (SELECT " + strings.Join(checks, " OR ") + " FROM candidates)"
	pageBranch := "SELECT page._ord AS _ord, src._id AS _id, src._doc AS _doc FROM page CROSS JOIN " + s.table + " AS src ON src.rowid=page._rowid"
	return cte + "SELECT _id, _doc FROM (" + probe + " UNION ALL " + pageBranch + ") ORDER BY _ord ASC", args, nil
}

func scanSelected(ctx context.Context, q sqlExecQuerier, stmt string, args []any, filter datastore.Filter, keep func(storedRow), bounded bool) (bool, error) {
	rows, err := q.QueryContext(ctx, stmt, args...)
	if err != nil {
		return false, mapSQLiteErr(err)
	}
	defer func() { _ = rows.Close() }() // read-only cursor; rows.Err reports iteration errors
	for rows.Next() {
		var id, raw sql.NullString
		if err := rows.Scan(&id, &raw); err != nil {
			return false, err
		}
		if !id.Valid {
			return true, nil
		}
		doc, err := datastore.UnmarshalCanonicalJSON([]byte(raw.String))
		if err != nil {
			return false, err
		}
		match, err := datastore.MatchFilter(doc, filter)
		if err != nil {
			return false, err
		}
		if match {
			keep(storedRow{id: id.String, doc: doc})
		} else if bounded {
			return true, nil
		}
	}
	return false, rows.Err()
}
