package driver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const pgProjIndexPrefix = "_pr_idx_"

type persistedColumnMeta struct {
	Field      string               `json:"field"`
	ColumnName string               `json:"columnName"`
	Type       datastore.ColumnType `json:"type"`
}

func pgProjectedColumnIdent(raw string) string {
	sanitized := sanitizeIdentFragment(strings.TrimPrefix(strings.TrimSpace(raw), "_p_"))
	base := "_p_" + sanitized
	if len(base) <= maxPGIdentLen {
		return base
	}
	sum := sha256.Sum256([]byte(raw))
	suffix := hex.EncodeToString(sum[:4])
	keep := maxPGIdentLen - 1 - len(suffix)
	return base[:keep] + "_" + suffix
}

func pgProjectedIndexIdent(tableName, colName string) string {
	prefix := strings.TrimPrefix(tableName, "col_")
	base := pgProjIndexPrefix + prefix + "_" + strings.TrimPrefix(colName, "_p_")
	if len(base) <= maxPGIdentLen {
		return base
	}
	sum := sha256.Sum256([]byte(tableName + ":proj:" + colName))
	suffix := hex.EncodeToString(sum[:4])
	keep := maxPGIdentLen - 1 - len(suffix)
	return base[:keep] + "_" + suffix
}

func normalizePGProjectedColumn(col datastore.ProjectedColumn) (persistedColumnMeta, string, error) {
	field := strings.TrimSpace(col.Field)
	if field == "" || field == "_id" {
		return persistedColumnMeta{}, "", fmt.Errorf("%w: invalid projected column field %q", datastore.ErrInvalidQuery, col.Field)
	}
	if err := datastore.ValidateFieldPath(field); err != nil {
		return persistedColumnMeta{}, "", err
	}
	var pgType string
	switch col.Type {
	case datastore.ColText:
		pgType = "TEXT"
	case datastore.ColInt64, datastore.ColTimestampMs:
		pgType = "BIGINT"
	case datastore.ColFloat64:
		pgType = "DOUBLE PRECISION"
	case datastore.ColBool:
		pgType = "BOOLEAN"
	default:
		return persistedColumnMeta{}, "", fmt.Errorf("%w: unsupported projected column type %q for field %q", datastore.ErrInvalidQuery, col.Type, field)
	}
	identSrc := strings.TrimSpace(col.Column)
	if identSrc == "" {
		identSrc = field
	}
	colIdent := pgProjectedColumnIdent(identSrc)
	return persistedColumnMeta{
		Field:      field,
		ColumnName: colIdent,
		Type:       col.Type,
	}, pgType, nil
}

func compileProjectedColumnsDDL(tableName string, cols []datastore.ProjectedColumn) ([]persistedColumnMeta, []string, error) {
	if len(cols) == 0 {
		return nil, nil, nil
	}
	quotedTable := QuoteIdent(tableName)
	seenField := map[string]persistedColumnMeta{}
	var metas []persistedColumnMeta
	var stmts []string
	for _, c := range cols {
		norm, pgType, err := normalizePGProjectedColumn(c)
		if err != nil {
			return nil, nil, err
		}
		if prev, exists := seenField[norm.Field]; exists {
			if prev.ColumnName != norm.ColumnName || prev.Type != norm.Type {
				return nil, nil, fmt.Errorf("%w: conflicting projected column definition for %q", datastore.ErrInvalidQuery, norm.Field)
			}
			continue
		}
		seenField[norm.Field] = norm
		metas = append(metas, norm)
		stmts = append(stmts, fmt.Sprintf(
			`ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s`,
			quotedTable, QuoteIdent(norm.ColumnName), pgType,
		))
		idxName := pgProjectedIndexIdent(tableName, norm.ColumnName)
		stmts = append(stmts, fmt.Sprintf(
			`CREATE INDEX IF NOT EXISTS %s ON %s (%s)`,
			QuoteIdent(idxName), quotedTable, QuoteIdent(norm.ColumnName),
		))
	}
	slices.SortFunc(metas, func(a, b persistedColumnMeta) int {
		return strings.Compare(a.Field, b.Field)
	})
	return metas, stmts, nil
}

func (m *collectionMeta) lookupProjectedColumn(field string) (persistedColumnMeta, bool) {
	if m == nil || len(m.columns) == 0 {
		return persistedColumnMeta{}, false
	}
	for _, c := range m.columns {
		if c.Field == field {
			return c, true
		}
	}
	return persistedColumnMeta{}, false
}

func extractPGProjectedScalar(doc datastore.Document, col persistedColumnMeta) any {
	if doc == nil {
		return nil
	}
	raw, ok := datastore.ExtractPath(doc, col.Field)
	if !ok || raw == nil {
		return nil
	}
	switch col.Type {
	case datastore.ColText:
		if s, ok := raw.(string); ok {
			return s
		}
		return nil
	case datastore.ColBool:
		if b, ok := raw.(bool); ok {
			return b
		}
		return nil
	case datastore.ColInt64:
		if v, ok := coercePGInt64(raw); ok {
			return v
		}
		return nil
	case datastore.ColFloat64:
		if v, ok := coercePGFloat64(raw); ok {
			return v
		}
		return nil
	case datastore.ColTimestampMs:
		if ts, ok := parseTimestampValue(raw); ok && !ts.IsZero() {
			return ts.UTC().UnixMilli()
		}
		return nil
	default:
		return nil
	}
}

func coercePGInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint:
		if uint64(x) <= math.MaxInt64 {
			return int64(x), true
		}
	case uint8:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint64:
		if x <= math.MaxInt64 {
			return int64(x), true
		}
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) && math.Trunc(x) == x && x >= float64(math.MinInt64) && x < float64(math.MaxInt64) {
			return int64(x), true
		}
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i, true
		}
		if f, err := x.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && math.Trunc(f) == f {
			return int64(f), true
		}
	}
	return 0, false
}

func coercePGFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			return x, true
		}
	case float32:
		f := float64(x)
		if !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f, true
		}
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		if i, ok := coercePGInt64(v); ok {
			return float64(i), true
		}
	case json.Number:
		if f, err := x.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f, true
		}
	}
	return 0, false
}

func buildPGInsertStmt(tableName string, cols []persistedColumnMeta) string {
	if len(cols) == 0 {
		return fmt.Sprintf(`INSERT INTO %s ("_id", "_doc", "_expires_at") VALUES ($1, $2::jsonb, $3)`, QuoteIdent(tableName))
	}
	names := make([]string, 0, 3+len(cols))
	names = append(names, `"_id"`, `"_doc"`, `"_expires_at"`)
	vals := make([]string, 0, 3+len(cols))
	vals = append(vals, "$1", "$2::jsonb", "$3")
	for i, c := range cols {
		names = append(names, QuoteIdent(c.ColumnName))
		vals = append(vals, fmt.Sprintf("$%d", 4+i))
	}
	return fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, QuoteIdent(tableName), strings.Join(names, ", "), strings.Join(vals, ", "))
}

func buildPGUpsertStmt(tableName string, cols []persistedColumnMeta) string {
	if len(cols) == 0 {
		return fmt.Sprintf(
			`INSERT INTO %s ("_id", "_doc", "_expires_at") VALUES ($1, $2::jsonb, $3) `+
				`ON CONFLICT ("_id") DO UPDATE SET "_doc" = EXCLUDED."_doc", "_expires_at" = EXCLUDED."_expires_at"`,
			QuoteIdent(tableName),
		)
	}
	names := make([]string, 0, 3+len(cols))
	names = append(names, `"_id"`, `"_doc"`, `"_expires_at"`)
	vals := make([]string, 0, 3+len(cols))
	vals = append(vals, "$1", "$2::jsonb", "$3")
	sets := make([]string, 0, 2+len(cols))
	sets = append(sets, `"_doc" = EXCLUDED."_doc"`, `"_expires_at" = EXCLUDED."_expires_at"`)
	for i, c := range cols {
		q := QuoteIdent(c.ColumnName)
		names = append(names, q)
		vals = append(vals, fmt.Sprintf("$%d", 4+i))
		sets = append(sets, q+" = EXCLUDED."+q)
	}
	return fmt.Sprintf(
		`INSERT INTO %s (%s) VALUES (%s) ON CONFLICT ("_id") DO UPDATE SET %s`,
		QuoteIdent(tableName), strings.Join(names, ", "), strings.Join(vals, ", "), strings.Join(sets, ", "),
	)
}

func buildPGRowArgs(cols []persistedColumnMeta, id, rawJSON string, exp any, doc datastore.Document) []any {
	if len(cols) == 0 {
		return []any{id, rawJSON, exp}
	}
	args := make([]any, 0, 3+len(cols))
	args = append(args, id, rawJSON, exp)
	for _, c := range cols {
		args = append(args, extractPGProjectedScalar(doc, c))
	}
	return args
}

func (b *Backend) backfillPGProjectedColumns(ctx context.Context, tableName string, cols []persistedColumnMeta) error {
	if len(cols) == 0 {
		return nil
	}
	// Only scan rows where all projected columns are NULL so repeated startup EnsureCollection is a fast no-op.
	nullChecks := make([]string, len(cols))
	for i, c := range cols {
		nullChecks[i] = QuoteIdent(c.ColumnName) + " IS NULL"
	}
	q := fmt.Sprintf(`SELECT "_id", "_doc" FROM %s WHERE %s`, QuoteIdent(tableName), strings.Join(nullChecks, " AND "))
	rows, err := b.pool.Query(ctx, q)
	if err != nil {
		return MapPgError(err)
	}
	type item struct {
		id   string
		vals []any
	}
	var pending []item
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return MapPgError(err)
		}
		doc, err := datastore.UnmarshalCanonicalJSON(raw)
		if err != nil {
			rows.Close()
			return err
		}
		vals := make([]any, len(cols))
		anyNonNil := false
		for i, c := range cols {
			vals[i] = extractPGProjectedScalar(doc, c)
			if vals[i] != nil {
				anyNonNil = true
			}
		}
		if anyNonNil {
			pending = append(pending, item{id: id, vals: vals})
		}
	}
	rowErr := rows.Err()
	rows.Close()
	if rowErr != nil {
		return MapPgError(rowErr)
	}
	if len(pending) == 0 {
		return nil
	}

	assigns := make([]string, len(cols))
	for i, c := range cols {
		assigns[i] = fmt.Sprintf("%s = $%d", QuoteIdent(c.ColumnName), i+1)
	}
	upd := fmt.Sprintf(`UPDATE %s SET %s WHERE "_id" = $%d`, QuoteIdent(tableName), strings.Join(assigns, ", "), len(cols)+1)
	for _, p := range pending {
		args := append(p.vals, p.id)
		if _, err := b.pool.Exec(ctx, upd, args...); err != nil {
			return MapPgError(err)
		}
	}
	return nil
}

func (w *whereCompiler) tryCompileProjected(field string, op datastore.CmpOp, val any, vals []any) (string, bool, bool) {
	if w.meta == nil {
		return "", false, false
	}
	col, ok := w.meta.lookupProjectedColumn(field)
	if !ok || strings.Contains(col.Field, ".") {
		return "", false, false
	}
	valExpr, err := jsonbValueExpr(col.Field)
	if err != nil {
		return "", false, false
	}
	qCol := QuoteIdent(col.ColumnName)

	bindOne := func(v any) (any, bool) {
		switch col.Type {
		case datastore.ColText:
			s, ok := v.(string)
			return s, ok
		case datastore.ColBool:
			b, ok := v.(bool)
			return b, ok
		case datastore.ColInt64:
			return coercePGInt64(v)
		case datastore.ColFloat64:
			return coercePGFloat64(v)
		case datastore.ColTimestampMs:
			if t, ok := v.(time.Time); ok && t.Nanosecond()%1_000_000 == 0 {
				return t.UTC().UnixMilli(), true
			}
			return nil, false
		default:
			return nil, false
		}
	}

	switch op {
	case datastore.OpEq:
		if val == nil {
			return "", false, false
		}
		bound, ok := bindOne(val)
		if !ok {
			return "", false, false
		}
		ph := w.addArg(bound)
		if col.Type == datastore.ColText {
			arrPh := w.addArg([]string{bound.(string)})
			return fmt.Sprintf("(%s = %s OR (jsonb_typeof(%s)='array' AND %s ?| %s::text[]))", qCol, ph, valExpr, valExpr, arrPh), true, true
		}
		// Scalar projected column hit with sound fallback to MatchFilter only when _doc holds an array.
		return fmt.Sprintf("(%s = %s OR jsonb_typeof(%s)='array')", qCol, ph, valExpr), false, true
	case datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		if val == nil {
			return "", false, false
		}
		bound, ok := bindOne(val)
		if !ok {
			return "", false, false
		}
		ph := w.addArg(bound)
		cmp := sqlComparisonOp(op)
		if col.Type == datastore.ColText {
			return fmt.Sprintf(`(%s COLLATE "C" %s %s OR jsonb_typeof(%s)='array')`, qCol, cmp, ph, valExpr), false, true
		}
		return fmt.Sprintf("(%s %s %s OR jsonb_typeof(%s)='array')", qCol, cmp, ph, valExpr), false, true
	case datastore.OpIn:
		if len(vals) == 0 {
			return "FALSE", true, true
		}
		if col.Type == datastore.ColText {
			strs := make([]string, 0, len(vals))
			for _, v := range vals {
				s, ok := v.(string)
				if !ok {
					return "", false, false
				}
				strs = append(strs, s)
			}
			ph := w.addArg(strs)
			return fmt.Sprintf("(%s = ANY(%s::text[]) OR (jsonb_typeof(%s)='array' AND %s ?| %s::text[]))", qCol, ph, valExpr, valExpr, ph), true, true
		}
		return "", false, false
	default:
		return "", false, false
	}
}
