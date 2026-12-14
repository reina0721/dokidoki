package driver

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

var _ datastore.OnlineSnapshotter = (*sqliteBackend)(nil)

type persistedColumnMeta struct {
	Field      string               `json:"field"`
	ColumnName string               `json:"columnName"`
	Type       datastore.ColumnType `json:"type"`
}

func projIndexPrefix(tableName string) string {
	return "idx_" + tableName + "___proj_"
}

func normalizeProjectedColumn(col datastore.ProjectedColumn) (persistedColumnMeta, string, error) {
	field := strings.TrimSpace(col.Field)
	if field == "" || field == "_id" {
		return persistedColumnMeta{}, "", fmt.Errorf("%w: invalid projected column field %q", datastore.ErrInvalidQuery, col.Field)
	}
	if err := datastore.ValidateFieldPath(field); err != nil {
		return persistedColumnMeta{}, "", err
	}
	var sqlType string
	switch col.Type {
	case datastore.ColText:
		sqlType = "TEXT"
	case datastore.ColInt64, datastore.ColBool, datastore.ColTimestampMs:
		sqlType = "INTEGER"
	case datastore.ColFloat64:
		sqlType = "REAL"
	default:
		return persistedColumnMeta{}, "", fmt.Errorf("%w: unsupported projected column type %q for field %q", datastore.ErrInvalidQuery, col.Type, field)
	}
	rawIdent := strings.TrimSpace(col.Column)
	if rawIdent == "" {
		rawIdent = field
	}
	rawIdent = strings.TrimPrefix(rawIdent, "_p_")
	physCol := "_p_" + sanitizeIdentifierPart(rawIdent)
	return persistedColumnMeta{
		Field:      field,
		ColumnName: physCol,
		Type:       col.Type,
	}, sqlType, nil
}

func ensureProjectedColumnsTx(ctx context.Context, tx *sql.Tx, meta *collectionMeta, cols []datastore.ProjectedColumn) error {
	if len(cols) == 0 && len(meta.Columns) == 0 {
		return nil
	}
	existingTableCols := map[string]bool{}
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info(%s)`, quoteIdent(meta.TableName)))
	if err != nil {
		return mapSQLiteErr(err)
	}
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if scanErr := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); scanErr != nil {
			_ = rows.Close() // Scan failure aborts transaction; cursor close cannot recover state.
			return scanErr
		}
		existingTableCols[name] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}

	byField := make(map[string]persistedColumnMeta, len(meta.Columns)+len(cols))
	for _, existing := range meta.Columns {
		byField[existing.Field] = existing
	}

	var newlyAdded []persistedColumnMeta
	for _, c := range cols {
		norm, sqlType, normErr := normalizeProjectedColumn(c)
		if normErr != nil {
			return normErr
		}
		if prev, exists := byField[norm.Field]; exists && (prev.ColumnName != norm.ColumnName || prev.Type != norm.Type) {
			return fmt.Errorf("%w: projected column %q cannot change physical mapping (%s/%s -> %s/%s)",
				datastore.ErrInvalidQuery, norm.Field, prev.ColumnName, prev.Type, norm.ColumnName, norm.Type)
		}
		byField[norm.Field] = norm
		if !existingTableCols[norm.ColumnName] {
			alterSQL := fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`,
				quoteIdent(meta.TableName), quoteIdent(norm.ColumnName), sqlType)
			if _, execErr := tx.ExecContext(ctx, alterSQL); execErr != nil {
				return mapSQLiteErr(execErr)
			}
			existingTableCols[norm.ColumnName] = true
			newlyAdded = append(newlyAdded, norm)
		}
		idxName := projIndexPrefix(meta.TableName) + strings.TrimPrefix(norm.ColumnName, "_p_")
		idxSQL := fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s ON %s (%s)`,
			quoteIdent(idxName), quoteIdent(meta.TableName), quoteIdent(norm.ColumnName))
		if _, execErr := tx.ExecContext(ctx, idxSQL); execErr != nil {
			return mapSQLiteErr(execErr)
		}
	}

	meta.Columns = meta.Columns[:0]
	for _, item := range byField {
		meta.Columns = append(meta.Columns, item)
	}
	slices.SortFunc(meta.Columns, func(a, b persistedColumnMeta) int {
		return strings.Compare(a.Field, b.Field)
	})

	if len(newlyAdded) > 0 {
		if err := backfillProjectedColumnsTx(ctx, tx, meta.TableName, newlyAdded); err != nil {
			return err
		}
	}
	return nil
}

func backfillProjectedColumnsTx(ctx context.Context, tx *sql.Tx, tableName string, cols []persistedColumnMeta) error {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`SELECT _id, _doc FROM %s`, quoteIdent(tableName)))
	if err != nil {
		return mapSQLiteErr(err)
	}
	type pending struct {
		id   string
		vals []any
	}
	var updates []pending
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			_ = rows.Close() // Scan failure aborts transaction; cursor close cannot recover state.
			return err
		}
		doc, err := datastore.UnmarshalCanonicalJSON([]byte(raw))
		if err != nil {
			_ = rows.Close() // Decode failure aborts transaction; cursor close cannot recover state.
			return err
		}
		vals := make([]any, len(cols))
		for i, c := range cols {
			vals[i] = extractSQLiteProjectedScalar(doc, c)
		}
		updates = append(updates, pending{id: id, vals: vals})
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(updates) == 0 {
		return nil
	}

	assigns := make([]string, len(cols))
	for i, c := range cols {
		assigns[i] = quoteIdent(c.ColumnName) + " = ?"
	}
	stmt := fmt.Sprintf(`UPDATE %s SET %s WHERE _id = ?`, quoteIdent(tableName), strings.Join(assigns, ", "))
	for _, u := range updates {
		args := append(u.vals, u.id)
		if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
			return mapSQLiteErr(err)
		}
	}
	return nil
}

func extractSQLiteProjectedScalar(doc datastore.Document, col persistedColumnMeta) any {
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
			if b {
				return int64(1)
			}
			return int64(0)
		}
		return nil
	case datastore.ColInt64:
		if v, ok := coerceInt64(raw); ok {
			return v
		}
		return nil
	case datastore.ColFloat64:
		if v, ok := coerceFloat64(raw); ok {
			return v
		}
		return nil
	case datastore.ColTimestampMs:
		if ts, ok := parseTTLTime(raw); ok && !ts.IsZero() {
			return ts.UTC().UnixMilli()
		}
		return nil
	default:
		return nil
	}
}

func coerceInt64(v any) (int64, bool) {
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

func coerceFloat64(v any) (float64, bool) {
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
		if i, ok := coerceInt64(v); ok {
			return float64(i), true
		}
	case json.Number:
		if f, err := x.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f, true
		}
	}
	return 0, false
}

func (m *collectionMeta) lookupProjectedColumn(field string) (persistedColumnMeta, bool) {
	if m == nil || len(m.Columns) == 0 {
		return persistedColumnMeta{}, false
	}
	for _, c := range m.Columns {
		if c.Field == field {
			return c, true
		}
	}
	return persistedColumnMeta{}, false
}

func buildSQLiteInsertSQL(meta *collectionMeta, id, rawJSON string, exp sql.NullInt64, doc datastore.Document) (string, []any) {
	if len(meta.Columns) == 0 {
		return fmt.Sprintf(`INSERT INTO %s (_id, _doc, _expires_at) VALUES (?, ?, ?)`, quoteIdent(meta.TableName)),
			[]any{id, rawJSON, exp}
	}
	totalCols := 3 + len(meta.Columns)
	colNames := make([]string, 0, 1+len(meta.Columns))
	colNames = append(colNames, "_id, _doc, _expires_at")
	args := make([]any, 0, totalCols)
	args = append(args, id, rawJSON, exp)
	for _, c := range meta.Columns {
		colNames = append(colNames, quoteIdent(c.ColumnName))
		args = append(args, extractSQLiteProjectedScalar(doc, c))
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", totalCols), ", ")
	stmt := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`,
		quoteIdent(meta.TableName), strings.Join(colNames, ", "), placeholders)
	return stmt, args
}

func buildSQLiteUpdateSQL(meta *collectionMeta, oldID, newID, rawJSON string, exp sql.NullInt64, doc datastore.Document) (string, []any) {
	if len(meta.Columns) == 0 {
		return fmt.Sprintf(`UPDATE %s SET _id = ?, _doc = ?, _expires_at = ? WHERE _id = ?`, quoteIdent(meta.TableName)),
			[]any{newID, rawJSON, exp, oldID}
	}
	sets := make([]string, 0, 3+len(meta.Columns))
	sets = append(sets, "_id = ?", "_doc = ?", "_expires_at = ?")
	args := make([]any, 0, 4+len(meta.Columns))
	args = append(args, newID, rawJSON, exp)
	for _, c := range meta.Columns {
		sets = append(sets, quoteIdent(c.ColumnName)+" = ?")
		args = append(args, extractSQLiteProjectedScalar(doc, c))
	}
	args = append(args, oldID)
	stmt := fmt.Sprintf(`UPDATE %s SET %s WHERE _id = ?`, quoteIdent(meta.TableName), strings.Join(sets, ", "))
	return stmt, args
}

func buildSQLiteUpsertRawStmt(meta *collectionMeta) string {
	if len(meta.Columns) == 0 {
		return fmt.Sprintf(
			`INSERT INTO %s (_id, _doc, _expires_at) VALUES (?, ?, ?)
			 ON CONFLICT (_id) DO UPDATE SET _doc = excluded._doc, _expires_at = excluded._expires_at`,
			quoteIdent(meta.TableName),
		)
	}
	totalCols := 3 + len(meta.Columns)
	colNames := make([]string, 0, 1+len(meta.Columns))
	colNames = append(colNames, "_id, _doc, _expires_at")
	updates := make([]string, 0, 2+len(meta.Columns))
	updates = append(updates, "_doc = excluded._doc", "_expires_at = excluded._expires_at")
	for _, c := range meta.Columns {
		q := quoteIdent(c.ColumnName)
		colNames = append(colNames, q)
		updates = append(updates, q+" = excluded."+q)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", totalCols), ", ")
	return fmt.Sprintf(
		`INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (_id) DO UPDATE SET %s`,
		quoteIdent(meta.TableName),
		strings.Join(colNames, ", "),
		placeholders,
		strings.Join(updates, ", "),
	)
}

func buildSQLiteUpsertRawArgs(meta *collectionMeta, id, rawJSON string, exp sql.NullInt64, doc datastore.Document) []any {
	if len(meta.Columns) == 0 {
		return []any{id, rawJSON, exp}
	}
	args := make([]any, 0, 3+len(meta.Columns))
	args = append(args, id, rawJSON, exp)
	for _, c := range meta.Columns {
		args = append(args, extractSQLiteProjectedScalar(doc, c))
	}
	return args
}

// compileProjectedPredicate compiles an exact native-column B-tree pushdown predicate when f
// targets a top-level ProjectedColumn with a matching scalar argument, keeping array fallback safe.
func compileProjectedPredicate(f datastore.Filter, col persistedColumnMeta) (predicate, bool) {
	if strings.Contains(col.Field, ".") {
		return predicate{}, false
	}
	qCol := quoteIdent(col.ColumnName)
	arrCheck := fmt.Sprintf("json_type(_doc, '$.%s') = 'array'", col.Field)
	if !isSimpleJSONKey(col.Field) {
		p, err := compileJSONPath(col.Field)
		if err != nil {
			return predicate{}, false
		}
		arrCheck = fmt.Sprintf("json_type(_doc, '%s') = 'array'", p)
	}

	bindProjected := func(v any) (any, bool) {
		switch col.Type {
		case datastore.ColText:
			s, ok := v.(string)
			return s, ok
		case datastore.ColBool:
			b, ok := v.(bool)
			if !ok {
				return nil, false
			}
			if b {
				return int64(1), true
			}
			return int64(0), true
		case datastore.ColInt64:
			return coerceInt64(v)
		case datastore.ColFloat64:
			return coerceFloat64(v)
		case datastore.ColTimestampMs:
			if t, ok := v.(time.Time); ok {
				// Sub-millisecond precision falls back to full nano comparator.
				if t.Nanosecond()%1_000_000 != 0 {
					return nil, false
				}
				return t.UTC().UnixMilli(), true
			}
			return nil, false
		default:
			return nil, false
		}
	}

	switch f.Op {
	case datastore.OpEq, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		if f.Value == nil {
			return predicate{}, false
		}
		bound, ok := bindProjected(f.Value)
		if !ok {
			return predicate{}, false
		}
		op := sqlCmpOp(f.Op)
		return predicate{
			where:   fmt.Sprintf("(%s %s ? OR (%s IS NULL AND %s))", qCol, op, qCol, arrCheck),
			args:    []any{bound},
			recheck: fmt.Sprintf("(%s IS NULL AND %s)", qCol, arrCheck),
		}, true
	case datastore.OpIn:
		if len(f.Values) == 0 {
			return predicate{where: "0"}, true
		}
		if len(f.Values) > 500 {
			return predicate{}, false
		}
		args := make([]any, 0, len(f.Values))
		for _, v := range f.Values {
			b, ok := bindProjected(v)
			if !ok {
				return predicate{}, false
			}
			args = append(args, b)
		}
		ph := strings.Repeat("?,", len(args)-1) + "?"
		return predicate{
			where:   fmt.Sprintf("(%s IN (%s) OR (%s IS NULL AND %s))", qCol, ph, qCol, arrCheck),
			args:    args,
			recheck: fmt.Sprintf("(%s IS NULL AND %s)", qCol, arrCheck),
		}, true
	default:
		return predicate{}, false
	}
}

// ExportSnapshot exports a transactionally consistent online snapshot of the live SQLite database
// to destPath using SQLite's non-blocking VACUUM INTO command.
func (b *sqliteBackend) ExportSnapshot(ctx context.Context, destPath string) error {
	if b == nil || b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target := strings.TrimSpace(destPath)
	if target == "" {
		return fmt.Errorf("%w: snapshot destination path is required", datastore.ErrInvalidQuery)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf("create snapshot parent directory: %w", err)
	}
	if rmErr := os.Remove(target); rmErr != nil && !os.IsNotExist(rmErr) {
		return fmt.Errorf("clear existing snapshot destination %q: %w", target, rmErr)
	}
	escaped := strings.ReplaceAll(target, "'", "''")
	if _, err := b.db.ExecContext(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
		return fmt.Errorf("sqlite online VACUUM INTO %q: %w", target, err)
	}
	return os.Chmod(target, 0o600)
}
