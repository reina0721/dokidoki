package driver

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	sqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const maxCollectionNameLen = 128

func validateCollectionName(name string) error {
	if name == "" || len(name) > maxCollectionNameLen {
		return fmt.Errorf("%w: invalid collection name %q", datastore.ErrInvalidQuery, name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.'
		if !ok {
			return fmt.Errorf("%w: unsafe character %q in collection name %q", datastore.ErrInvalidQuery, c, name)
		}
	}
	return nil
}

// sanitizeTableName maps a validated logical collection name to a collision-free
// physical SQLite table name with the "col_" prefix.
func sanitizeTableName(name string) (string, error) {
	if err := validateCollectionName(name); err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(len(name) + 4)
	b.WriteString("col_")
	needsHash := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
			needsHash = true
		}
	}
	if needsHash {
		sum := sha256.Sum256([]byte(name))
		b.WriteByte('_')
		b.WriteString(hex.EncodeToString(sum[:4]))
	}
	return b.String(), nil
}

func sanitizeIdentifierPart(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	needsHash := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
			needsHash = true
		}
	}
	if b.Len() == 0 {
		sum := sha256.Sum256([]byte(raw))
		return hex.EncodeToString(sum[:6])
	}
	if needsHash {
		sum := sha256.Sum256([]byte(raw))
		b.WriteByte('_')
		b.WriteString(hex.EncodeToString(sum[:4]))
	}
	return b.String()
}

func quoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func physicalIndexName(tableName, logicalIndexName string) string {
	return "idx_" + tableName + "__" + sanitizeIdentifierPart(logicalIndexName)
}

func ttlIndexName(tableName string) string {
	return "idx_" + tableName + "___expires_at"
}

func guardIndexPrefix(tableName string) string {
	return "idx_" + tableName + "___guard_"
}

func compileGuardIndexDDLs(tableName string, idx datastore.IndexSpec) ([]string, error) {
	if len(idx.Keys) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	var ddls []string
	for _, k := range idx.Keys {
		if k.Field == "" || k.Field == "_id" {
			continue
		}
		if err := datastore.ValidateFieldPath(k.Field); err != nil {
			return nil, err
		}
		parts := strings.Split(k.Field, ".")
		for i := 1; i <= len(parts); i++ {
			prefix := strings.Join(parts[:i], ".")
			arrKey := "arr:" + prefix
			if !seen[arrKey] {
				seen[arrKey] = true
				tExpr, err := jsonTypeExpr(prefix)
				if err != nil {
					return nil, err
				}
				phys := guardIndexPrefix(tableName) + "arr_" + sanitizeIdentifierPart(prefix)
				ddls = append(ddls, fmt.Sprintf(
					"CREATE INDEX IF NOT EXISTS %s ON %s (%s) WHERE %s = 'array'",
					quoteIdent(phys), quoteIdent(tableName), tExpr, tExpr,
				))
			}
		}
		realKey := "real:" + k.Field
		if !seen[realKey] {
			seen[realKey] = true
			eExpr, err := jsonExtractExpr(k.Field)
			if err != nil {
				return nil, err
			}
			phys := guardIndexPrefix(tableName) + "real_" + sanitizeIdentifierPart(k.Field)
			ddls = append(ddls, fmt.Sprintf(
				"CREATE INDEX IF NOT EXISTS %s ON %s (typeof(%s)) WHERE typeof(%s) = 'real'",
				quoteIdent(phys), quoteIdent(tableName), eExpr, eExpr,
			))
		}
	}
	return ddls, nil
}

// compileJSONPath turns a validated dot-separated field path into a SQLite JSON1 path.
func compileJSONPath(field string) (string, error) {
	if err := datastore.ValidateFieldPath(field); err != nil {
		return "", err
	}
	parts := strings.Split(field, ".")
	var b strings.Builder
	b.Grow(len(field) + 4)
	b.WriteByte('$')
	for _, seg := range parts {
		if isSimpleJSONKey(seg) {
			b.WriteByte('.')
			b.WriteString(seg)
		} else {
			b.WriteString(`."`)
			b.WriteString(seg)
			b.WriteByte('"')
		}
	}
	return b.String(), nil
}

func isSimpleJSONKey(seg string) bool {
	if seg == "" {
		return false
	}
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if i == 0 {
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_') {
				return false
			}
			continue
		}
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

func jsonExtractExpr(field string) (string, error) {
	p, err := compileJSONPath(field)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("json_extract(_doc, '%s')", p), nil
}

func jsonTypeExpr(field string) (string, error) {
	p, err := compileJSONPath(field)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("json_type(_doc, '%s')", p), nil
}

// ancestorArrayChecks returns json_type(_doc, '<prefix>') = 'array' predicates for all
// ancestor segments (and optionally the leaf itself) so SQLite pushdown never drops
// documents whose fields traverse arrays.
func arrayGuardClauses(field string, includeLeaf bool) ([]string, error) {
	if err := datastore.ValidateFieldPath(field); err != nil {
		return nil, err
	}
	parts := strings.Split(field, ".")
	limit := len(parts) - 1
	if includeLeaf {
		limit = len(parts)
	}
	if limit <= 0 {
		return nil, nil
	}
	clauses := make([]string, 0, limit)
	for i := 1; i <= limit; i++ {
		prefix := strings.Join(parts[:i], ".")
		tExpr, err := jsonTypeExpr(prefix)
		if err != nil {
			return nil, err
		}
		clauses = append(clauses, tExpr+" = 'array'")
	}
	return clauses, nil
}

// validateFilter checks structural and syntactic validity of f before executing queries,
// ensuring malformed filters fail deterministically even on empty collections.
func validateFilter(f datastore.Filter) error {
	if f.IsEmpty() {
		return nil
	}
	switch f.Op {
	case datastore.OpAnd, datastore.OpOr:
		for _, child := range f.Children {
			if err := validateFilter(child); err != nil {
				return err
			}
		}
		return nil
	case datastore.OpNot:
		if f.Sub != nil {
			return validateFilter(*f.Sub)
		}
		return nil
	case datastore.OpElemMatch:
		if err := datastore.ValidateFieldPath(f.Field); err != nil {
			return err
		}
		if f.Sub == nil {
			return fmt.Errorf("%w: elem_match missing sub-filter", datastore.ErrInvalidQuery)
		}
		return validateFilterSub(*f.Sub)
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
			return fmt.Errorf("%w: unsupported field_cmp sub-op %q", datastore.ErrInvalidQuery, f.SubOp)
		}
	case datastore.OpExists, datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte, datastore.OpIn, datastore.OpNin, datastore.OpContains, datastore.OpPrefix:
		return datastore.ValidateFieldPath(f.Field)
	case datastore.OpRegex:
		if err := datastore.ValidateFieldPath(f.Field); err != nil {
			return err
		}
		pat := fmt.Sprint(f.Value)
		if f.CaseInsensitive {
			pat = "(?i)" + pat
		}
		if _, err := regexp.Compile(pat); err != nil {
			return fmt.Errorf("%w: invalid regex %q: %v", datastore.ErrInvalidQuery, pat, err)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown filter op %q", datastore.ErrInvalidQuery, f.Op)
	}
}

// validateFilterSub allows empty field paths inside OpElemMatch (scalar array elements).
func validateFilterSub(f datastore.Filter) error {
	if f.IsEmpty() {
		return nil
	}
	switch f.Op {
	case datastore.OpAnd, datastore.OpOr:
		for _, child := range f.Children {
			if err := validateFilterSub(child); err != nil {
				return err
			}
		}
		return nil
	case datastore.OpNot:
		if f.Sub != nil {
			return validateFilterSub(*f.Sub)
		}
		return nil
	case datastore.OpElemMatch:
		if f.Field != "" {
			if err := datastore.ValidateFieldPath(f.Field); err != nil {
				return err
			}
		}
		if f.Sub == nil {
			return fmt.Errorf("%w: elem_match missing sub-filter", datastore.ErrInvalidQuery)
		}
		return validateFilterSub(*f.Sub)
	case datastore.OpFieldCmp:
		if f.Field != "" {
			if err := datastore.ValidateFieldPath(f.Field); err != nil {
				return err
			}
		}
		if f.RightField != "" {
			if err := datastore.ValidateFieldPath(f.RightField); err != nil {
				return err
			}
		}
		return nil
	case datastore.OpRegex:
		if f.Field != "" {
			if err := datastore.ValidateFieldPath(f.Field); err != nil {
				return err
			}
		}
		pat := fmt.Sprint(f.Value)
		if f.CaseInsensitive {
			pat = "(?i)" + pat
		}
		if _, err := regexp.Compile(pat); err != nil {
			return fmt.Errorf("%w: invalid regex %q: %v", datastore.ErrInvalidQuery, pat, err)
		}
		return nil
	case datastore.OpExists, datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte, datastore.OpIn, datastore.OpNin, datastore.OpContains, datastore.OpPrefix:
		if f.Field != "" {
			return datastore.ValidateFieldPath(f.Field)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown filter op %q", datastore.ErrInvalidQuery, f.Op)
	}
}

func sqlCmpOp(op datastore.CmpOp) string {
	switch op {
	case datastore.OpEq:
		return "="
	case datastore.OpNe:
		return "!="
	case datastore.OpGt:
		return ">"
	case datastore.OpGte:
		return ">="
	case datastore.OpLt:
		return "<"
	case datastore.OpLte:
		return "<="
	default:
		return ""
	}
}

// normalizeSQLBindScalar converts ordinary text and numbers for type-checked predicates.
// Temporal comparisons use a separate UTC key to preserve subsecond precision.
func normalizeSQLBindScalar(v any) (any, bool) {
	switch x := v.(type) {
	case string:
		return x, true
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
		return nil, false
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
		return nil, false
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		return f, true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, false
		}
		return x, true
	default:
		return nil, false
	}
}

// compilePartialIndexWhere compiles an IndexSpec.PartialFilter into a parameter-free
// deterministic SQLite expression legal inside CREATE [UNIQUE] INDEX ... WHERE.
func compilePartialIndexWhere(f datastore.Filter) (string, error) {
	if f.IsEmpty() {
		return "", nil
	}
	switch f.Op {
	case datastore.OpAnd:
		if len(f.Children) == 0 {
			return "", nil
		}
		parts := make([]string, 0, len(f.Children))
		for _, child := range f.Children {
			expr, err := compilePartialIndexWhere(child)
			if err != nil {
				return "", err
			}
			if expr != "" {
				parts = append(parts, "("+expr+")")
			}
		}
		return strings.Join(parts, " AND "), nil
	case datastore.OpOr:
		if len(f.Children) == 0 {
			return "", nil
		}
		parts := make([]string, 0, len(f.Children))
		for _, child := range f.Children {
			expr, err := compilePartialIndexWhere(child)
			if err != nil {
				return "", err
			}
			if expr != "" {
				parts = append(parts, "("+expr+")")
			}
		}
		return strings.Join(parts, " OR "), nil
	case datastore.OpNot:
		if f.Sub == nil {
			return "", nil
		}
		expr, err := compilePartialIndexWhere(*f.Sub)
		if err != nil {
			return "", err
		}
		if expr == "" {
			return "", nil
		}
		return "NOT (" + expr + ")", nil
	case datastore.OpExists:
		want, _ := f.Value.(bool)
		tExpr, err := jsonTypeExpr(f.Field)
		if err != nil {
			return "", err
		}
		if want {
			return tExpr + " IS NOT NULL", nil
		}
		return tExpr + " IS NULL", nil
	case datastore.OpEq:
		if f.Value == nil {
			tExpr, err := jsonTypeExpr(f.Field)
			if err != nil {
				return "", err
			}
			return "(" + tExpr + " IS NULL OR " + tExpr + " = 'null')", nil
		}
		if b, ok := f.Value.(bool); ok {
			tExpr, err := jsonTypeExpr(f.Field)
			if err != nil {
				return "", err
			}
			if b {
				return tExpr + " = 'true'", nil
			}
			return tExpr + " = 'false'", nil
		}
		eExpr, err := jsonExtractExpr(f.Field)
		if err != nil {
			return "", err
		}
		lit, err := sqlLiteral(f.Value)
		if err != nil {
			return "", err
		}
		return eExpr + " = " + lit, nil
	case datastore.OpNe:
		if f.Value == nil {
			tExpr, err := jsonTypeExpr(f.Field)
			if err != nil {
				return "", err
			}
			return "(" + tExpr + " IS NOT NULL AND " + tExpr + " != 'null')", nil
		}
		if b, ok := f.Value.(bool); ok {
			tExpr, err := jsonTypeExpr(f.Field)
			if err != nil {
				return "", err
			}
			if b {
				return "(" + tExpr + " IS NULL OR " + tExpr + " != 'true')", nil
			}
			return "(" + tExpr + " IS NULL OR " + tExpr + " != 'false')", nil
		}
		eExpr, err := jsonExtractExpr(f.Field)
		if err != nil {
			return "", err
		}
		lit, err := sqlLiteral(f.Value)
		if err != nil {
			return "", err
		}
		return "(" + eExpr + " IS NULL OR " + eExpr + " != " + lit + ")", nil
	case datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		eExpr, err := jsonExtractExpr(f.Field)
		if err != nil {
			return "", err
		}
		lit, err := sqlLiteral(f.Value)
		if err != nil {
			return "", err
		}
		return eExpr + " " + sqlCmpOp(f.Op) + " " + lit, nil
	case datastore.OpIn:
		if len(f.Values) == 0 {
			return "0", nil
		}
		eExpr, err := jsonExtractExpr(f.Field)
		if err != nil {
			return "", err
		}
		lits := make([]string, 0, len(f.Values))
		for _, v := range f.Values {
			lit, err := sqlLiteral(v)
			if err != nil {
				return "", err
			}
			lits = append(lits, lit)
		}
		return eExpr + " IN (" + strings.Join(lits, ", ") + ")", nil
	case datastore.OpNin:
		if len(f.Values) == 0 {
			return "1", nil
		}
		eExpr, err := jsonExtractExpr(f.Field)
		if err != nil {
			return "", err
		}
		lits := make([]string, 0, len(f.Values))
		for _, v := range f.Values {
			lit, err := sqlLiteral(v)
			if err != nil {
				return "", err
			}
			lits = append(lits, lit)
		}
		return "(" + eExpr + " IS NULL OR " + eExpr + " NOT IN (" + strings.Join(lits, ", ") + "))", nil
	case datastore.OpFieldCmp:
		lExpr, err := jsonExtractExpr(f.Field)
		if err != nil {
			return "", err
		}
		rExpr, err := jsonExtractExpr(f.RightField)
		if err != nil {
			return "", err
		}
		op := sqlCmpOp(f.SubOp)
		if op == "" {
			return "", fmt.Errorf("%w: unsupported partial index field_cmp op %q", datastore.ErrInvalidQuery, f.SubOp)
		}
		return lExpr + " " + op + " " + rExpr, nil
	default:
		return "", fmt.Errorf("%w: unsupported partial index filter op %q", datastore.ErrInvalidQuery, f.Op)
	}
}

func sqlLiteral(v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "NULL", nil
	case bool:
		if x {
			return "1", nil
		}
		return "0", nil
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'", nil
	case time.Time:
		s := x.UTC().Format(time.RFC3339Nano)
		return "'" + strings.ReplaceAll(s, "'", "''") + "'", nil
	case int:
		return strconv.FormatInt(int64(x), 10), nil
	case int8:
		return strconv.FormatInt(int64(x), 10), nil
	case int16:
		return strconv.FormatInt(int64(x), 10), nil
	case int32:
		return strconv.FormatInt(int64(x), 10), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case uint:
		return strconv.FormatUint(uint64(x), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(x), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(x), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(x), 10), nil
	case uint64:
		if x <= math.MaxInt64 {
			return strconv.FormatUint(x, 10), nil
		}
		return "", fmt.Errorf("%w: uint64 literal %d exceeds SQLite int64 range", datastore.ErrInvalidQuery, x)
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("%w: non-finite float literal", datastore.ErrInvalidQuery)
		}
		return strconv.FormatFloat(f, 'g', -1, 64), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "", fmt.Errorf("%w: non-finite float literal", datastore.ErrInvalidQuery)
		}
		return strconv.FormatFloat(x, 'g', -1, 64), nil
	default:
		return "", fmt.Errorf("%w: unsupported partial index literal type %T", datastore.ErrInvalidQuery, v)
	}
}

func compileCreateIndexSQL(tableName string, idx datastore.IndexSpec) (physName string, logicalName string, ddl string, keySummary []string, err error) {
	if len(idx.Keys) == 0 {
		return "", "", "", nil, fmt.Errorf("%w: index %q requires at least one key", datastore.ErrInvalidQuery, idx.Name)
	}
	logicalName = strings.TrimSpace(idx.Name)
	if logicalName == "" {
		parts := make([]string, 0, len(idx.Keys))
		for _, k := range idx.Keys {
			parts = append(parts, fmt.Sprintf("%s_%d", k.Field, k.Direction))
		}
		logicalName = strings.Join(parts, "__")
	}
	physName = physicalIndexName(tableName, logicalName)

	keyExprs := make([]string, 0, len(idx.Keys))
	keySummary = make([]string, 0, len(idx.Keys))
	for _, k := range idx.Keys {
		eExpr, err := jsonExtractExpr(k.Field)
		if err != nil {
			return "", "", "", nil, err
		}
		dir := "ASC"
		if k.Direction == datastore.KeyDesc {
			dir = "DESC"
		}
		keyExprs = append(keyExprs, eExpr+" "+dir)
		keySummary = append(keySummary, k.Field)
	}

	var whereClause string
	if !idx.PartialFilter.IsEmpty() {
		w, err := compilePartialIndexWhere(idx.PartialFilter)
		if err != nil {
			return "", "", "", nil, err
		}
		if w != "" {
			whereClause = " WHERE " + w
		}
	}

	uniqueKW := ""
	if idx.Unique {
		uniqueKW = "UNIQUE "
	}
	ddl = fmt.Sprintf(
		"CREATE %sINDEX IF NOT EXISTS %s ON %s (%s)%s",
		uniqueKW,
		quoteIdent(physName),
		quoteIdent(tableName),
		strings.Join(keyExprs, ", "),
		whereClause,
	)
	return physName, logicalName, ddl, keySummary, nil
}

func mapSQLiteErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, datastore.ErrDuplicateKey) ||
		errors.Is(err, datastore.ErrNotFound) ||
		errors.Is(err, datastore.ErrInvalidQuery) ||
		errors.Is(err, datastore.ErrUnavailable) ||
		errors.Is(err, transaction.ErrCrossOwnerTransaction) {
		return err
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return fmt.Errorf("%w: %v", datastore.ErrDuplicateKey, err)
		}
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "PRIMARY KEY constraint failed") {
		return fmt.Errorf("%w: %v", datastore.ErrDuplicateKey, err)
	}
	return err
}
