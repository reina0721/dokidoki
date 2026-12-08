package driver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	metaCollectionsTable = "_dokidoki_collections"
	metaSequencesTable   = "_dokidoki_sequences"
	maxPGIdentLen        = 63
	ttlLiveCondition     = `("_expires_at" IS NULL OR "_expires_at" > NOW())`
)

// InitMetaTablesDDL returns idempotent DDL statements for internal driver metadata tables.
func InitMetaTablesDDL() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS "` + metaCollectionsTable + `" (` +
			`"name" TEXT PRIMARY KEY, ` +
			`"table_name" TEXT NOT NULL UNIQUE, ` +
			`"primary_key" TEXT NOT NULL DEFAULT '_id', ` +
			`"retention_at" TEXT NOT NULL DEFAULT '', ` +
			`"ttl_rules" JSONB NOT NULL DEFAULT '[]'::jsonb, ` +
			`"updated_at" TIMESTAMPTZ NOT NULL DEFAULT NOW()` +
			`)`,
		`CREATE TABLE IF NOT EXISTS "` + metaSequencesTable + `" (` +
			`"owner" TEXT NOT NULL, ` +
			`"seq_key" TEXT NOT NULL, ` +
			`"val" BIGINT NOT NULL, ` +
			`PRIMARY KEY ("owner", "seq_key")` +
			`)`,
	}
}

// TableName validates a logical collection name and returns its collision-free physical PostgreSQL table name.
func TableName(collection string) (string, error) {
	if collection == "" || len(collection) > 128 {
		return "", fmt.Errorf("%w: invalid collection name %q", datastore.ErrInvalidQuery, collection)
	}
	plainLower := true
	for i := 0; i < len(collection); i++ {
		c := collection[i]
		isLowerAlnum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'
		isAllowed := isLowerAlnum || (c >= 'A' && c <= 'Z') || c == '.' || c == '-'
		if !isAllowed {
			return "", fmt.Errorf("%w: unsafe character %q in collection name %q", datastore.ErrInvalidQuery, c, collection)
		}
		if !isLowerAlnum {
			plainLower = false
		}
	}
	if plainLower && len("col_")+len(collection) <= maxPGIdentLen {
		return "col_" + collection, nil
	}
	var b strings.Builder
	b.Grow(len(collection))
	for i := 0; i < len(collection); i++ {
		c := collection[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
			b.WriteByte(c)
		case c >= 'A' && c <= 'Z':
			b.WriteByte(c + ('a' - 'A'))
		default:
			b.WriteByte('_')
		}
	}
	sanitized := b.String()
	sum := sha256.Sum256([]byte(collection))
	suffix := hex.EncodeToString(sum[:4])
	maxPrefix := maxPGIdentLen - len("col_") - 1 - len(suffix)
	if len(sanitized) > maxPrefix {
		sanitized = sanitized[:maxPrefix]
	}
	return "col_" + sanitized + "_" + suffix, nil
}

// QuoteIdent quotes a PostgreSQL identifier safely.
func QuoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func quoteLiteral(s string) string {
	return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
}

func jsonbTextExpr(field string) (string, error) {
	if err := datastore.ValidateFieldPath(field); err != nil {
		return "", err
	}
	parts := strings.Split(field, ".")
	return fmt.Sprintf("(_doc#>>'{%s}')", strings.Join(parts, ",")), nil
}

func jsonbValueExpr(field string) (string, error) {
	if err := datastore.ValidateFieldPath(field); err != nil {
		return "", err
	}
	parts := strings.Split(field, ".")
	if len(parts) == 1 {
		return fmt.Sprintf("(_doc->'%s')", parts[0]), nil
	}
	return fmt.Sprintf("(_doc#>'{%s}')", strings.Join(parts, ",")), nil
}

func indexIdent(tableName, rawName string) string {
	prefix := strings.TrimPrefix(tableName, "col_")
	sanitized := sanitizeIdentFragment(rawName)
	base := "idx_" + prefix + "_" + sanitized
	plainLower := rawName != ""
	for i := 0; i < len(rawName); i++ {
		c := rawName[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
			plainLower = false
			break
		}
	}
	if plainLower && len(base) <= maxPGIdentLen {
		return base
	}
	sum := sha256.Sum256([]byte(tableName + ":" + rawName))
	suffix := hex.EncodeToString(sum[:4])
	keep := maxPGIdentLen - 1 - len(suffix)
	if len(base) > keep {
		base = base[:keep]
	}
	return base + "_" + suffix
}

func sanitizeIdentFragment(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
			b.WriteByte(c)
		case c >= 'A' && c <= 'Z':
			b.WriteByte(c + ('a' - 'A'))
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "idx"
	}
	return out
}

func deriveIndexName(spec datastore.IndexSpec) string {
	if name := strings.TrimSpace(spec.Name); name != "" {
		return name
	}
	parts := make([]string, 0, len(spec.Keys)+1)
	for _, k := range spec.Keys {
		dir := "asc"
		switch k.Direction {
		case datastore.KeyDesc:
			dir = "desc"
		case datastore.KeyMultikey:
			dir = "gin"
		}
		parts = append(parts, k.Field+"_"+dir)
	}
	if spec.ExpireAfter > 0 {
		parts = append(parts, "ttl")
	}
	return strings.Join(parts, "_")
}

// CompileCollectionDDL compiles a CollectionSpec into idempotent PostgreSQL table and index DDL statements.
func CompileCollectionDDL(spec datastore.CollectionSpec) ([]string, error) {
	tableName, err := TableName(spec.Name)
	if err != nil {
		return nil, err
	}
	if spec.PrimaryKey != "" {
		if err := datastore.ValidateFieldPath(spec.PrimaryKey); err != nil {
			return nil, err
		}
	}
	if spec.RetentionAt != "" {
		if err := datastore.ValidateFieldPath(spec.RetentionAt); err != nil {
			return nil, err
		}
	}

	quotedTable := QuoteIdent(tableName)
	stmts := []string{
		fmt.Sprintf(
			`CREATE TABLE IF NOT EXISTS %s ("_id" TEXT PRIMARY KEY, "_doc" JSONB NOT NULL, "_expires_at" TIMESTAMPTZ)`,
			quotedTable,
		),
	}

	hasTTLIndex := false
	for _, idx := range spec.Indexes {
		idxDDLs, isTTL, err := CompileIndexDDL(tableName, idx)
		if err != nil {
			return nil, err
		}
		if isTTL {
			hasTTLIndex = true
		}
		stmts = append(stmts, idxDDLs...)
	}

	if spec.RetentionAt != "" && !hasTTLIndex {
		ttlIdxName := indexIdent(tableName, "expires_at_ttl")
		stmts = append(stmts, fmt.Sprintf(
			`CREATE INDEX IF NOT EXISTS %s ON %s ("_expires_at" ASC) WHERE "_expires_at" IS NOT NULL`,
			QuoteIdent(ttlIdxName),
			quotedTable,
		))
	}

	return stmts, nil
}

// CompileIndexDDL compiles one declarative IndexSpec into native PostgreSQL CREATE INDEX DDL statement(s).
func CompileIndexDDL(tableName string, spec datastore.IndexSpec) ([]string, bool, error) {
	if len(spec.Keys) == 0 && spec.ExpireAfter <= 0 {
		return nil, false, fmt.Errorf("%w: index %q requires at least one key", datastore.ErrInvalidQuery, spec.Name)
	}
	for _, k := range spec.Keys {
		if err := datastore.ValidateFieldPath(k.Field); err != nil {
			return nil, false, err
		}
		if k.Direction != datastore.KeyAsc && k.Direction != datastore.KeyDesc && k.Direction != datastore.KeyMultikey && k.Direction != 0 {
			return nil, false, fmt.Errorf("%w: unsupported key direction %d on field %q", datastore.ErrInvalidQuery, k.Direction, k.Field)
		}
	}

	var partialSQL string
	if !spec.PartialFilter.IsEmpty() {
		var err error
		partialSQL, err = CompilePartialFilterSQL(spec.PartialFilter)
		if err != nil {
			return nil, false, err
		}
	}

	quotedTable := QuoteIdent(tableName)
	baseName := deriveIndexName(spec)

	// TTL index compiles to an index on "_expires_at" (with optional partial filter).
	if spec.ExpireAfter > 0 {
		if spec.Unique {
			return nil, false, fmt.Errorf("%w: TTL index %q cannot be unique", datastore.ErrInvalidQuery, spec.Name)
		}
		idxName := indexIdent(tableName, baseName)
		whereClause := `"_expires_at" IS NOT NULL`
		if partialSQL != "" {
			whereClause = whereClause + " AND (" + partialSQL + ")"
		}
		stmt := fmt.Sprintf(
			`CREATE INDEX IF NOT EXISTS %s ON %s ("_expires_at" ASC) WHERE %s`,
			QuoteIdent(idxName),
			quotedTable,
			whereClause,
		)
		return []string{stmt}, true, nil
	}

	var multikeys []datastore.IndexKey
	var scalars []datastore.IndexKey
	for _, k := range spec.Keys {
		if k.Direction == datastore.KeyMultikey {
			multikeys = append(multikeys, k)
		} else {
			scalars = append(scalars, k)
		}
	}

	if len(multikeys) > 0 && spec.Unique {
		return nil, false, fmt.Errorf("%w: multikey GIN index %q cannot be unique", datastore.ErrInvalidQuery, spec.Name)
	}

	var out []string
	if len(multikeys) > 0 {
		ginParts := make([]string, 0, len(multikeys))
		for _, k := range multikeys {
			expr, err := jsonbValueExpr(k.Field)
			if err != nil {
				return nil, false, err
			}
			ginParts = append(ginParts, expr+" jsonb_path_ops")
		}
		ginName := indexIdent(tableName, baseName)
		if len(scalars) > 0 {
			ginName = indexIdent(tableName, baseName+"_gin")
		}
		stmt := fmt.Sprintf(
			`CREATE INDEX IF NOT EXISTS %s ON %s USING GIN (%s)`,
			QuoteIdent(ginName),
			quotedTable,
			strings.Join(ginParts, ", "),
		)
		if partialSQL != "" {
			stmt += " WHERE " + partialSQL
		}
		out = append(out, stmt)
	}

	if len(scalars) > 0 {
		keyParts := make([]string, 0, len(scalars))
		for _, k := range scalars {
			dir := "ASC"
			if k.Direction == datastore.KeyDesc {
				dir = "DESC"
			}
			if k.Field == "_id" {
				keyParts = append(keyParts, `"_id" `+dir)
				continue
			}
			expr, err := jsonbTextExpr(k.Field)
			if err != nil {
				return nil, false, err
			}
			keyParts = append(keyParts, expr+" "+dir)
		}
		uniqueKW := ""
		if spec.Unique {
			uniqueKW = "UNIQUE "
		}
		btreeName := indexIdent(tableName, baseName)
		stmt := fmt.Sprintf(
			`CREATE %sINDEX IF NOT EXISTS %s ON %s (%s)`,
			uniqueKW,
			QuoteIdent(btreeName),
			quotedTable,
			strings.Join(keyParts, ", "),
		)
		if partialSQL != "" {
			stmt += " WHERE " + partialSQL
		}
		out = append(out, stmt)
	}

	return out, false, nil
}

// CompilePartialFilterSQL compiles an IndexSpec.PartialFilter into an IMMUTABLE literal
// PostgreSQL WHERE predicate suitable for CREATE INDEX ... WHERE (...).
func CompilePartialFilterSQL(f datastore.Filter) (string, error) {
	if f.IsEmpty() {
		return "", nil
	}
	switch f.Op {
	case datastore.OpAnd:
		if len(f.Children) == 0 {
			return "", nil
		}
		parts := make([]string, 0, len(f.Children))
		for _, ch := range f.Children {
			sql, err := CompilePartialFilterSQL(ch)
			if err != nil {
				return "", err
			}
			if sql != "" {
				parts = append(parts, "("+sql+")")
			}
		}
		return strings.Join(parts, " AND "), nil
	case datastore.OpOr:
		if len(f.Children) == 0 {
			return "", nil
		}
		parts := make([]string, 0, len(f.Children))
		for _, ch := range f.Children {
			sql, err := CompilePartialFilterSQL(ch)
			if err != nil {
				return "", err
			}
			if sql != "" {
				parts = append(parts, "("+sql+")")
			}
		}
		return strings.Join(parts, " OR "), nil
	case datastore.OpNot:
		if f.Sub == nil {
			return "", fmt.Errorf("%w: partial filter NOT missing sub-filter", datastore.ErrInvalidQuery)
		}
		inner, err := CompilePartialFilterSQL(*f.Sub)
		if err != nil {
			return "", err
		}
		if inner == "" {
			return "", nil
		}
		return "NOT (" + inner + ")", nil
	case datastore.OpExists:
		valExpr, err := jsonbValueExpr(f.Field)
		if err != nil {
			return "", err
		}
		want, _ := f.Value.(bool)
		if want {
			return valExpr + " IS NOT NULL", nil
		}
		return valExpr + " IS NULL", nil
	case datastore.OpEq:
		textExpr, err := jsonbTextExpr(f.Field)
		if err != nil {
			return "", err
		}
		valExpr, err := jsonbValueExpr(f.Field)
		if err != nil {
			return "", err
		}
		if f.Value == nil {
			return textExpr + " IS NULL", nil
		}
		if f.Field == "_id" {
			return fmt.Sprintf(`"_id" = %s`, quoteLiteral(fmt.Sprint(f.Value))), nil
		}
		switch v := f.Value.(type) {
		case string:
			return fmt.Sprintf("%s = %s", textExpr, quoteLiteral(v)), nil
		case bool:
			if v {
				return valExpr + " = 'true'::jsonb", nil
			}
			return valExpr + " = 'false'::jsonb", nil
		case time.Time:
			return fmt.Sprintf("%s = %s", textExpr, quoteLiteral(v.UTC().Format(time.RFC3339Nano))), nil
		default:
			if numLit, ok := formatNumericLiteral(f.Value); ok {
				return fmt.Sprintf("%s = '%s'::jsonb", valExpr, numLit), nil
			}
			return fmt.Sprintf("%s = %s", textExpr, quoteLiteral(fmt.Sprint(f.Value))), nil
		}
	case datastore.OpNe:
		textExpr, err := jsonbTextExpr(f.Field)
		if err != nil {
			return "", err
		}
		valExpr, err := jsonbValueExpr(f.Field)
		if err != nil {
			return "", err
		}
		if f.Value == nil {
			return textExpr + " IS NOT NULL", nil
		}
		if f.Field == "_id" {
			return fmt.Sprintf(`"_id" <> %s`, quoteLiteral(fmt.Sprint(f.Value))), nil
		}
		switch v := f.Value.(type) {
		case string:
			return fmt.Sprintf("(%s IS NULL OR %s <> %s)", textExpr, textExpr, quoteLiteral(v)), nil
		case bool:
			lit := "'false'::jsonb"
			if v {
				lit = "'true'::jsonb"
			}
			return fmt.Sprintf("(%s IS NULL OR %s <> %s)", valExpr, valExpr, lit), nil
		default:
			if numLit, ok := formatNumericLiteral(f.Value); ok {
				return fmt.Sprintf("(%s IS NULL OR %s <> '%s'::jsonb)", valExpr, valExpr, numLit), nil
			}
			return fmt.Sprintf("(%s IS NULL OR %s <> %s)", textExpr, textExpr, quoteLiteral(fmt.Sprint(f.Value))), nil
		}
	case datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		textExpr, err := jsonbTextExpr(f.Field)
		if err != nil {
			return "", err
		}
		valExpr, err := jsonbValueExpr(f.Field)
		if err != nil {
			return "", err
		}
		sqlOp := sqlComparisonOp(f.Op)
		if numLit, ok := formatNumericLiteral(f.Value); ok {
			return fmt.Sprintf("(CASE WHEN jsonb_typeof(%s) = 'number' THEN %s::numeric END) %s %s", valExpr, textExpr, sqlOp, numLit), nil
		}
		if s, ok := f.Value.(string); ok {
			return fmt.Sprintf("(jsonb_typeof(%s) = 'string' AND %s COLLATE \"C\" %s %s)", valExpr, textExpr, sqlOp, quoteLiteral(s)), nil
		}
		if t, ok := f.Value.(time.Time); ok {
			return fmt.Sprintf("(jsonb_typeof(%s) = 'string' AND %s COLLATE \"C\" %s %s)", valExpr, textExpr, sqlOp, quoteLiteral(t.UTC().Format(time.RFC3339Nano))), nil
		}
		return "", fmt.Errorf("%w: unsupported partial filter comparison value type %T", datastore.ErrInvalidQuery, f.Value)
	case datastore.OpIn:
		textExpr, err := jsonbTextExpr(f.Field)
		if err != nil {
			return "", err
		}
		valExpr, err := jsonbValueExpr(f.Field)
		if err != nil {
			return "", err
		}
		if len(f.Values) == 0 {
			return "FALSE", nil
		}
		allStr := true
		lits := make([]string, 0, len(f.Values))
		for _, v := range f.Values {
			s, ok := v.(string)
			if !ok {
				allStr = false
				break
			}
			lits = append(lits, quoteLiteral(s))
		}
		if allStr {
			if f.Field == "_id" {
				return fmt.Sprintf(`"_id" IN (%s)`, strings.Join(lits, ", ")), nil
			}
			return fmt.Sprintf("(%s IN (%s) OR %s ?| ARRAY[%s])", textExpr, strings.Join(lits, ", "), valExpr, strings.Join(lits, ", ")), nil
		}
		jsonLits := make([]string, 0, len(f.Values))
		for _, v := range f.Values {
			raw, err := json.Marshal(v)
			if err != nil {
				return "", fmt.Errorf("%w: marshal partial filter value: %v", datastore.ErrInvalidQuery, err)
			}
			jsonLits = append(jsonLits, quoteLiteral(string(raw))+"::jsonb")
		}
		return fmt.Sprintf("%s IN (%s)", valExpr, strings.Join(jsonLits, ", ")), nil
	default:
		return "", fmt.Errorf("%w: unsupported operator %q in partial index filter", datastore.ErrInvalidQuery, f.Op)
	}
}

// CompiledWhere represents a parameterized PostgreSQL WHERE predicate and its positional arguments ($1..$N).
// When Exact is false, the SQL predicate is a sound superset filter and callers must apply
// datastore.MatchFilter on returned rows for full semantic fidelity.
type CompiledWhere struct {
	SQL   string
	Args  []any
	Exact bool
}

type whereCompiler struct {
	args []any
}

func (w *whereCompiler) addArg(v any) string {
	w.args = append(w.args, v)
	return fmt.Sprintf("$%d", len(w.args))
}

// CompileFilter compiles an engine-neutral Filter into a sound, parameterized PostgreSQL WHERE clause.
func CompileFilter(f datastore.Filter) (CompiledWhere, error) {
	if err := ValidateFilter(f); err != nil {
		return CompiledWhere{}, err
	}
	if f.IsEmpty() {
		return CompiledWhere{SQL: "TRUE", Exact: true}, nil
	}
	wc := &whereCompiler{}
	sql, exact, err := wc.compile(f)
	if err != nil {
		return CompiledWhere{}, err
	}
	if sql == "" {
		sql = "TRUE"
	}
	return CompiledWhere{SQL: sql, Args: wc.args, Exact: exact}, nil
}

// CompileFilterWithTTL compiles f combined with the collection TTL liveness guard.
func CompileFilterWithTTL(f datastore.Filter) (CompiledWhere, error) {
	c, err := CompileFilter(f)
	if err != nil {
		return CompiledWhere{}, err
	}
	if c.SQL == "" || c.SQL == "TRUE" {
		c.SQL = ttlLiveCondition
		return c, nil
	}
	c.SQL = ttlLiveCondition + " AND (" + c.SQL + ")"
	return c, nil
}

// ValidateFilter validates all field paths and structural invariants in f before execution.
func ValidateFilter(f datastore.Filter) error {
	return validateFilterRec(f, false)
}

func validateFilterRec(f datastore.Filter, insideElemMatch bool) error {
	if f.IsEmpty() {
		return nil
	}
	switch f.Op {
	case datastore.OpAnd, datastore.OpOr:
		for _, ch := range f.Children {
			if err := validateFilterRec(ch, insideElemMatch); err != nil {
				return err
			}
		}
		return nil
	case datastore.OpNot:
		if f.Sub == nil {
			return nil
		}
		return validateFilterRec(*f.Sub, insideElemMatch)
	case datastore.OpFieldCmp:
		if err := datastore.ValidateFieldPath(f.Field); err != nil {
			return err
		}
		if err := datastore.ValidateFieldPath(f.RightField); err != nil {
			return err
		}
		switch f.SubOp {
		case datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
			return nil
		default:
			return fmt.Errorf("%w: invalid field_cmp sub-operator %q", datastore.ErrInvalidQuery, f.SubOp)
		}
	case datastore.OpElemMatch:
		if err := datastore.ValidateFieldPath(f.Field); err != nil {
			return err
		}
		if f.Sub == nil {
			return fmt.Errorf("%w: elem_match missing sub-filter", datastore.ErrInvalidQuery)
		}
		return validateFilterRec(*f.Sub, true)
	case datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte,
		datastore.OpIn, datastore.OpNin, datastore.OpExists, datastore.OpContains, datastore.OpPrefix, datastore.OpRegex:
		if f.Field == "" && insideElemMatch {
			return nil
		}
		return datastore.ValidateFieldPath(f.Field)
	default:
		return fmt.Errorf("%w: unknown filter operator %q", datastore.ErrInvalidQuery, f.Op)
	}
}

func (w *whereCompiler) compile(f datastore.Filter) (string, bool, error) {
	if f.IsEmpty() {
		return "TRUE", true, nil
	}
	switch f.Op {
	case datastore.OpAnd:
		var clauses []string
		exact := true
		for _, ch := range f.Children {
			sql, ex, err := w.compile(ch)
			if err != nil {
				return "", false, err
			}
			if !ex {
				exact = false
			}
			if sql == "FALSE" {
				return "FALSE", true, nil
			}
			if sql != "" && sql != "TRUE" {
				clauses = append(clauses, "("+sql+")")
			}
		}
		if len(clauses) == 0 {
			return "TRUE", exact, nil
		}
		return strings.Join(clauses, " AND "), exact, nil

	case datastore.OpOr:
		if len(f.Children) == 0 {
			return "TRUE", true, nil
		}
		var clauses []string
		exact := true
		for _, ch := range f.Children {
			sql, ex, err := w.compile(ch)
			if err != nil {
				return "", false, err
			}
			if !ex {
				exact = false
			}
			if sql == "" || sql == "TRUE" {
				// Any non-pushable OR branch makes the entire OR unconstrained at SQL level.
				return "TRUE", false, nil
			}
			if sql != "FALSE" {
				clauses = append(clauses, "("+sql+")")
			}
		}
		if len(clauses) == 0 {
			return "FALSE", true, nil
		}
		return strings.Join(clauses, " OR "), exact, nil

	case datastore.OpNot:
		if f.Sub == nil {
			return "TRUE", true, nil
		}
		// Soundness: negating an approximate superset predicate would create false negatives.
		// Only push down NOT when the inner predicate compiled with exact semantics.
		snap := len(w.args)
		sql, ex, err := w.compile(*f.Sub)
		if err != nil {
			return "", false, err
		}
		if !ex {
			w.args = w.args[:snap]
			return "TRUE", false, nil
		}
		if sql == "TRUE" {
			return "FALSE", true, nil
		}
		if sql == "FALSE" {
			return "TRUE", true, nil
		}
		return "NOT (" + sql + ")", true, nil

	case datastore.OpExists:
		want, _ := f.Value.(bool)
		valExpr, err := jsonbValueExpr(f.Field)
		if err != nil {
			return "", false, err
		}
		parts := strings.Split(f.Field, ".")
		if len(parts) == 1 {
			if want {
				return valExpr + " IS NOT NULL", true, nil
			}
			return valExpr + " IS NULL", true, nil
		}
		if want {
			return wrapPrefixArrayGuard(valExpr+" IS NOT NULL", parts), false, nil
		}
		// If a prefix segment is an array, _doc#>'{a,b}' is NULL so this remains a sound superset.
		return valExpr + " IS NULL", false, nil

	case datastore.OpEq:
		return w.compileEq(f.Field, f.Value)

	case datastore.OpNe:
		return w.compileNe(f.Field, f.Value)

	case datastore.OpIn:
		return w.compileIn(f.Field, f.Values)

	case datastore.OpNin:
		return w.compileNin(f.Field, f.Values)

	case datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		return w.compileRange(f.Field, f.Op, f.Value)

	case datastore.OpPrefix:
		return w.compileLike(f.Field, fmt.Sprint(f.Value), true, f.CaseInsensitive)

	case datastore.OpContains:
		return w.compileLike(f.Field, fmt.Sprint(f.Value), false, f.CaseInsensitive)

	case datastore.OpElemMatch:
		parts := strings.Split(f.Field, ".")
		valExpr, err := jsonbValueExpr(f.Field)
		if err != nil {
			return "", false, err
		}
		if len(parts) == 1 {
			return fmt.Sprintf("jsonb_typeof(%s) = 'array'", valExpr), false, nil
		}
		return wrapPrefixArrayGuard(fmt.Sprintf("jsonb_typeof(%s) = 'array'", valExpr), parts), false, nil

	case datastore.OpRegex, datastore.OpFieldCmp:
		return "TRUE", false, nil

	default:
		return "", false, fmt.Errorf("%w: unknown filter operator %q", datastore.ErrInvalidQuery, f.Op)
	}
}

func (w *whereCompiler) compileEq(field string, val any) (string, bool, error) {
	if field == "_id" {
		if val == nil {
			return "FALSE", true, nil
		}
		ph := w.addArg(fmt.Sprint(val))
		return fmt.Sprintf(`"_id" = %s`, ph), true, nil
	}

	textExpr, err := jsonbTextExpr(field)
	if err != nil {
		return "", false, err
	}
	valExpr, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	parts := strings.Split(field, ".")

	if val == nil {
		base := fmt.Sprintf("(%s IS NULL OR (jsonb_typeof(%s) = 'array' AND %s @> '[null]'::jsonb))", textExpr, valExpr, valExpr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	}

	switch v := val.(type) {
	case string:
		pScalar := w.addArg(v)
		pArr := w.addArg([]string{v})
		base := fmt.Sprintf("(%s = %s OR %s ?| %s::text[])", textExpr, pScalar, valExpr, pArr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	case bool:
		bJSON := "false"
		if v {
			bJSON = "true"
		}
		pVal := w.addArg(bJSON)
		pArr := w.addArg("[" + bJSON + "]")
		base := fmt.Sprintf("(%s = %s::jsonb OR (jsonb_typeof(%s) = 'array' AND %s @> %s::jsonb))", valExpr, pVal, valExpr, valExpr, pArr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	case time.Time:
		ts := v.UTC().Format(time.RFC3339Nano)
		pScalar := w.addArg(ts)
		pArr := w.addArg([]string{ts})
		// Also include numeric epoch-ms candidates if stored as numbers; MatchFilter verifies exact instant.
		base := fmt.Sprintf("(%s = %s OR %s ?| %s::text[] OR jsonb_typeof(%s) = 'number')", textExpr, pScalar, valExpr, pArr, valExpr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	default:
		if numLit, ok := formatNumericLiteral(val); ok {
			pVal := w.addArg(numLit)
			pArr := w.addArg("[" + numLit + "]")
			base := fmt.Sprintf("(%s = %s::jsonb OR (jsonb_typeof(%s) = 'array' AND %s @> %s::jsonb))", valExpr, pVal, valExpr, valExpr, pArr)
			return wrapPrefixArrayGuard(base, parts), false, nil
		}
		return "TRUE", false, nil
	}
}

func (w *whereCompiler) compileNe(field string, val any) (string, bool, error) {
	if field == "_id" {
		if val == nil {
			return "TRUE", true, nil
		}
		ph := w.addArg(fmt.Sprint(val))
		return fmt.Sprintf(`"_id" <> %s`, ph), true, nil
	}
	textExpr, err := jsonbTextExpr(field)
	if err != nil {
		return "", false, err
	}
	valExpr, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	parts := strings.Split(field, ".")
	if val == nil {
		return wrapPrefixArrayGuard(textExpr+" IS NOT NULL", parts), false, nil
	}
	if s, ok := val.(string); ok {
		ph := w.addArg(s)
		base := fmt.Sprintf("(%s IS NULL OR %s <> %s OR jsonb_typeof(%s) = 'array')", textExpr, textExpr, ph, valExpr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	}
	return "TRUE", false, nil
}

func (w *whereCompiler) compileIn(field string, vals []any) (string, bool, error) {
	if len(vals) == 0 {
		return "FALSE", true, nil
	}
	if field == "_id" {
		ids := make([]string, 0, len(vals))
		for _, v := range vals {
			if v != nil {
				ids = append(ids, fmt.Sprint(v))
			}
		}
		if len(ids) == 0 {
			return "FALSE", true, nil
		}
		ph := w.addArg(ids)
		return fmt.Sprintf(`"_id" = ANY(%s::text[])`, ph), true, nil
	}

	textExpr, err := jsonbTextExpr(field)
	if err != nil {
		return "", false, err
	}
	valExpr, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	parts := strings.Split(field, ".")

	allStrings := true
	strs := make([]string, 0, len(vals))
	for _, v := range vals {
		s, ok := v.(string)
		if !ok {
			allStrings = false
			break
		}
		strs = append(strs, s)
	}
	if allStrings {
		ph := w.addArg(strs)
		base := fmt.Sprintf("(%s = ANY(%s::text[]) OR %s ?| %s::text[])", textExpr, ph, valExpr, ph)
		return wrapPrefixArrayGuard(base, parts), false, nil
	}

	// Handle numeric/bool/mixed IN lists using JSONB values while staying array-sound.
	hasNil := false
	jsonElems := make([]string, 0, len(vals))
	for _, v := range vals {
		if v == nil {
			hasNil = true
			continue
		}
		if t, ok := v.(time.Time); ok {
			v = t.UTC().Format(time.RFC3339Nano)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return "TRUE", false, nil
		}
		jsonElems = append(jsonElems, string(raw))
	}
	var branches []string
	if hasNil {
		branches = append(branches, textExpr+" IS NULL")
	}
	if len(jsonElems) > 0 {
		phs := make([]string, 0, len(jsonElems))
		for _, elem := range jsonElems {
			phs = append(phs, w.addArg(elem)+"::jsonb")
		}
		branches = append(branches, fmt.Sprintf("%s IN (%s)", valExpr, strings.Join(phs, ", ")))
	}
	branches = append(branches, fmt.Sprintf("jsonb_typeof(%s) = 'array'", valExpr))
	return wrapPrefixArrayGuard("("+strings.Join(branches, " OR ")+")", parts), false, nil
}

func (w *whereCompiler) compileNin(field string, vals []any) (string, bool, error) {
	if len(vals) == 0 {
		return "TRUE", true, nil
	}
	if field == "_id" {
		ids := make([]string, 0, len(vals))
		for _, v := range vals {
			if v != nil {
				ids = append(ids, fmt.Sprint(v))
			}
		}
		if len(ids) == 0 {
			return "TRUE", true, nil
		}
		ph := w.addArg(ids)
		return fmt.Sprintf(`NOT ("_id" = ANY(%s::text[]))`, ph), true, nil
	}
	return "TRUE", false, nil
}

func (w *whereCompiler) compileRange(field string, op datastore.CmpOp, val any) (string, bool, error) {
	if val == nil {
		return "FALSE", true, nil
	}
	sqlOp := sqlComparisonOp(op)
	if field == "_id" {
		if s, ok := val.(string); ok {
			ph := w.addArg(s)
			return fmt.Sprintf(`"_id" COLLATE "C" %s %s`, sqlOp, ph), true, nil
		}
		return "FALSE", true, nil
	}

	textExpr, err := jsonbTextExpr(field)
	if err != nil {
		return "", false, err
	}
	valExpr, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	parts := strings.Split(field, ".")

	if numLit, ok := formatNumericLiteral(val); ok {
		ph := w.addArg(numLit)
		base := fmt.Sprintf("((CASE WHEN jsonb_typeof(%s) = 'number' THEN %s::numeric END) %s (%s)::numeric OR jsonb_typeof(%s) = 'array')", valExpr, textExpr, sqlOp, ph, valExpr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	}
	if s, ok := val.(string); ok {
		ph := w.addArg(s)
		base := fmt.Sprintf("((jsonb_typeof(%s) = 'string' AND %s COLLATE \"C\" %s %s) OR jsonb_typeof(%s) = 'array')", valExpr, textExpr, sqlOp, ph, valExpr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	}
	if t, ok := val.(time.Time); ok {
		// RFC3339Nano omits trailing zeros ('.' < 'Z' in ASCII). Use 1-second truncated UTC prefix
		// bounds so SQL pruning stays 100% sound while datastore.MatchFilter verifies exact nanoseconds.
		utc := t.UTC()
		var bound, boundOp string
		switch op {
		case datastore.OpGt, datastore.OpGte:
			bound = utc.Truncate(time.Second).Format("2006-01-02T15:04:05")
			boundOp = ">="
		case datastore.OpLt, datastore.OpLte:
			bound = utc.Truncate(time.Second).Add(time.Second).Format("2006-01-02T15:04:05")
			boundOp = "<"
		}
		ph := w.addArg(bound)
		base := fmt.Sprintf("((jsonb_typeof(%s) = 'string' AND %s COLLATE \"C\" %s %s) OR jsonb_typeof(%s) IN ('number', 'array'))", valExpr, textExpr, boundOp, ph, valExpr)
		return wrapPrefixArrayGuard(base, parts), false, nil
	}
	return "TRUE", false, nil
}

func (w *whereCompiler) compileLike(field, pattern string, prefixOnly, caseInsensitive bool) (string, bool, error) {
	if caseInsensitive && !isASCII(pattern) {
		return "TRUE", false, nil
	}
	escaped := escapeLikePattern(pattern)
	likeArg := "%" + escaped + "%"
	if prefixOnly {
		likeArg = escaped + "%"
	}
	op := "LIKE"
	if caseInsensitive {
		op = "ILIKE"
	}
	if field == "_id" {
		ph := w.addArg(likeArg)
		return fmt.Sprintf(`"_id" %s %s ESCAPE '\'`, op, ph), !caseInsensitive, nil
	}
	textExpr, err := jsonbTextExpr(field)
	if err != nil {
		return "", false, err
	}
	valExpr, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	parts := strings.Split(field, ".")
	ph := w.addArg(likeArg)
	base := fmt.Sprintf("(%s %s %s ESCAPE '\\' OR jsonb_typeof(%s) = 'array')", textExpr, op, ph, valExpr)
	return wrapPrefixArrayGuard(base, parts), false, nil
}

func wrapPrefixArrayGuard(expr string, parts []string) string {
	if len(parts) <= 1 {
		return expr
	}
	guards := make([]string, 0, len(parts)-1)
	for i := 1; i < len(parts); i++ {
		if i == 1 {
			guards = append(guards, fmt.Sprintf("jsonb_typeof(_doc->'%s') = 'array'", parts[0]))
		} else {
			guards = append(guards, fmt.Sprintf("jsonb_typeof(_doc#>'{%s}') = 'array'", strings.Join(parts[:i], ",")))
		}
	}
	return "(" + expr + " OR " + strings.Join(guards, " OR ") + ")"
}

func sqlComparisonOp(op datastore.CmpOp) string {
	switch op {
	case datastore.OpGt:
		return ">"
	case datastore.OpGte:
		return ">="
	case datastore.OpLt:
		return "<"
	case datastore.OpLte:
		return "<="
	default:
		return "="
	}
}

func formatNumericLiteral(v any) (string, bool) {
	switch x := v.(type) {
	case int:
		return strconv.FormatInt(int64(x), 10), true
	case int8:
		return strconv.FormatInt(int64(x), 10), true
	case int16:
		return strconv.FormatInt(int64(x), 10), true
	case int32:
		return strconv.FormatInt(int64(x), 10), true
	case int64:
		return strconv.FormatInt(x, 10), true
	case uint:
		return strconv.FormatUint(uint64(x), 10), true
	case uint8:
		return strconv.FormatUint(uint64(x), 10), true
	case uint16:
		return strconv.FormatUint(uint64(x), 10), true
	case uint32:
		return strconv.FormatUint(uint64(x), 10), true
	case uint64:
		return strconv.FormatUint(x, 10), true
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', -1, 32), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "", false
		}
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case json.Number:
		s := x.String()
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return s, true
		}
		return "", false
	default:
		return "", false
	}
}

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// MapPgError translates PostgreSQL driver errors into canonical datastore sentinel errors.
func MapPgError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return datastore.ErrNotFound
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		if pgErr.Code == "23505" {
			if pgErr.ConstraintName != "" {
				return fmt.Errorf("%w: %s", datastore.ErrDuplicateKey, pgErr.ConstraintName)
			}
			return datastore.ErrDuplicateKey
		}
	}
	return err
}
