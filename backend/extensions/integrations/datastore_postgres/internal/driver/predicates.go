package driver

import (
	"fmt"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func hasNumericPathSegment(field string) bool {
	for seg := range strings.SplitSeq(field, ".") {
		if seg == "" {
			continue
		}
		allDigits := true
		for i := 0; i < len(seg); i++ {
			if seg[i] < '0' || seg[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return true
		}
	}
	return false
}

// A dot path may cross arrays of subdocuments or index arrays via numeric segments.
// Keep those candidates for MatchFilter without wrapping positive predicates in COALESCE,
// so PostgreSQL can match B-tree expression indexes and partial array guard indexes via BitmapOr.
func checkedPredicate(field, expr string) (string, bool, error) {
	parts := strings.Split(field, ".")
	if hasNumericPathSegment(field) {
		return "TRUE", false, nil
	}
	return wrapPrefixArrayGuard(expr, parts), len(parts) == 1, nil
}

// Scalar filters also match direct array elements, without recursively flattening nested arrays.
func anyValue(value string, pred func(string) string) string {
	return fmt.Sprintf("(CASE WHEN jsonb_typeof(%[1]s)='array' THEN EXISTS (SELECT 1 FROM jsonb_array_elements(%[1]s) AS elem(v) WHERE %[2]s) ELSE %[3]s END)", value, pred("elem.v"), pred(value))
}

func (w *whereCompiler) compileEq(field string, val any) (string, bool, error) {
	if field == "_id" {
		if val == nil {
			return "FALSE", true, nil
		}
		return `"_id" = ` + w.addArg(fmt.Sprint(val)), true, nil
	}
	if sql, exact, hit := w.tryCompileProjected(field, datastore.OpEq, val, nil); hit {
		return sql, exact, nil
	}
	if hasNumericPathSegment(field) {
		return "TRUE", false, nil
	}
	value, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	if val == nil {
		return checkedPredicate(field, value+" IS NULL OR "+anyValue(value, func(v string) string { return v + " = 'null'::jsonb" }))
	}
	switch x := val.(type) {
	case string:
		txt, err := jsonbTextExpr(field)
		if err != nil {
			return "", false, err
		}
		scalar, array := w.addArg(x), w.addArg([]string{x})
		return checkedPredicate(field, fmt.Sprintf("(jsonb_typeof(%[1]s)='string' AND %[2]s = %[3]s) OR (jsonb_typeof(%[1]s)='array' AND %[1]s ?| %[4]s::text[])", value, txt, scalar, array))
	case time.Time:
		return w.compareTime(field, value, "=", x)
	case bool:
		ph := w.addArg(fmt.Sprint(x))
		return checkedPredicate(field, anyValue(value, func(v string) string { return v + " = " + ph + "::jsonb" }))
	}
	if n, ok := formatNumericLiteral(val); ok {
		return w.compareNumber(field, value, "=", n)
	}
	return "TRUE", false, nil
}

func (w *whereCompiler) compileNe(field string, val any) (string, bool, error) {
	return w.compile(datastore.Not(datastore.Eq(field, val)))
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
		return `"_id" = ANY(` + w.addArg(ids) + "::text[])", true, nil
	}
	if sql, exact, hit := w.tryCompileProjected(field, datastore.OpIn, nil, vals); hit {
		return sql, exact, nil
	}
	if hasNumericPathSegment(field) {
		return "TRUE", false, nil
	}
	stringsOnly := make([]string, 0, len(vals))
	for _, v := range vals {
		s, ok := v.(string)
		if !ok {
			terms := make([]datastore.Filter, 0, len(vals))
			for _, v := range vals {
				terms = append(terms, datastore.Eq(field, v))
			}
			return w.compile(datastore.And(datastore.Exists(field, true), datastore.Or(terms...)))
		}
		stringsOnly = append(stringsOnly, s)
	}
	value, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	txt, err := jsonbTextExpr(field)
	if err != nil {
		return "", false, err
	}
	ph := w.addArg(stringsOnly)
	return checkedPredicate(field, fmt.Sprintf("(jsonb_typeof(%[1]s)='string' AND %[2]s = ANY(%[3]s::text[])) OR (jsonb_typeof(%[1]s)='array' AND %[1]s ?| %[3]s::text[])", value, txt, ph))
}

func (w *whereCompiler) compileNin(field string, vals []any) (string, bool, error) {
	return w.compile(datastore.Not(datastore.InAny(field, vals...)))
}

func (w *whereCompiler) compileRange(field string, op datastore.CmpOp, val any) (string, bool, error) {
	if val == nil {
		return "FALSE", true, nil
	}
	cmp := sqlComparisonOp(op)
	if field == "_id" {
		if s, ok := val.(string); ok {
			return `"_id" COLLATE "C" ` + cmp + " " + w.addArg(s), true, nil
		}
		return "FALSE", true, nil
	}
	if sql, exact, hit := w.tryCompileProjected(field, op, val, nil); hit {
		return sql, exact, nil
	}
	if hasNumericPathSegment(field) {
		return "TRUE", false, nil
	}
	value, err := jsonbValueExpr(field)
	if err != nil {
		return "", false, err
	}
	if n, ok := formatNumericLiteral(val); ok {
		return w.compareNumber(field, value, cmp, n)
	}
	switch x := val.(type) {
	case time.Time:
		return w.compareTime(field, value, cmp, x)
	case string:
		ph := w.addArg(x)
		return checkedPredicate(field, anyValue(value, func(v string) string {
			return "jsonb_typeof(" + v + ")='string' AND (" + v + ` #>> '{}') COLLATE "C" ` + cmp + " " + ph
		}))
	case bool:
		ph := w.addArg(fmt.Sprint(x))
		return checkedPredicate(field, anyValue(value, func(v string) string {
			return "jsonb_typeof(" + v + ")='boolean' AND " + v + " " + cmp + " " + ph + "::jsonb"
		}))
	}
	return "TRUE", false, nil
}

func (w *whereCompiler) compareNumber(field, value, op, n string) (string, bool, error) {
	ph := w.addArg(n)
	return checkedPredicate(field, anyValue(value, func(v string) string {
		// Guard casts with CASE. PostgreSQL can reorder ordinary AND terms.
		return fmt.Sprintf("(CASE WHEN jsonb_typeof(%s)='number' THEN (%s #>> '{}')::numeric END) %s (%s)::numeric", v, v, op, ph)
	}))
}

// Canonical timestamps are UTC RFC3339Nano strings. PostgreSQL timestamp rounds
// to microseconds, so keep fractional digits separate. Epoch numbers are milliseconds.
// A full 400-year Gregorian cycle preserves leap dates and maps year zero
// onto a representable PostgreSQL year. The epoch is shifted by the same cycle.
func epochNanos(v string) string {
	return fmt.Sprintf(`(CASE jsonb_typeof(%[1]s)
 WHEN 'number' THEN trunc((%[1]s #>> '{}')::numeric)*1000000
 WHEN 'string' THEN CASE WHEN %[1]s = '""'::jsonb THEN -62135596800000000000 ELSE (
 SELECT CASE WHEN d[1] IS NOT NULL AND (d[3]::int<=28 OR d[3]::int<=extract(day from make_date(400+d[1]::int,d[2]::int,1)+interval '1 month - 1 day'))
 THEN ((make_date(400+d[1]::int,d[2]::int,d[3]::int)-DATE '2370-01-01')::numeric*86400+
 d[4]::int*3600+d[5]::int*60+d[6]::int-
 CASE WHEN d[8] IS NULL THEN 0 ELSE (d[9]::int*3600+d[10]::int*60)*CASE WHEN d[8]='-' THEN -1 ELSE 1 END END
 )*1000000000+COALESCE(rpad(d[7],9,'0')::int,0) END
 FROM regexp_match(%[1]s #>> '{}','^([0-9]{4})-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):([0-5][0-9]):([0-5][0-9])(?:[.]([0-9]{1,9}))?(?:Z|([+-])([01][0-9]|2[0-3]):([0-5][0-9]))$') AS stamp(d)
 ) END END)`, v)
}

const utcPattern = `'^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]([.][0-9]{1,9})?Z$'`

func (w *whereCompiler) compareTime(field, value, op string, t time.Time) (string, bool, error) {
	utc := t.UTC()
	if utc.Year() < 0 || utc.Year() > 9999 {
		return "TRUE", false, nil
	}
	seconds, nanos := w.addArg(utc.Unix()), w.addArg(utc.Nanosecond())
	instant := w.addArg(strings.TrimSuffix(utc.Format(time.RFC3339Nano), "Z"))
	return checkedPredicate(field, anyValue(value, func(v string) string {
		slow := epochNanos(v) + " " + op + " (" + seconds + "::bigint::numeric*1000000000+" + nanos + "::int)"
		// Canonical UTC values need no calendar conversion. A missing fraction sorts
		// before positive fractions once the terminal Z is removed.
		return fmt.Sprintf(`(CASE WHEN jsonb_typeof(%[1]s)='string' AND
    CASE WHEN (%[1]s #>> '{}') ~ %[2]s THEN
    substr(%[1]s #>> '{}',9,2) <= '28' OR substr(%[1]s #>> '{}',9,2)::int <=
    extract(day from make_date(400+left(%[1]s #>> '{}',4)::int,substr(%[1]s #>> '{}',6,2)::int,1)+interval '1 month - 1 day')
    ELSE FALSE END THEN (CASE WHEN length(%[1]s #>> '{}')=20 THEN left(%[1]s #>> '{}',-1) ELSE rtrim(rtrim(left(%[1]s #>> '{}',-1),'0'),'.') END) COLLATE "C" %[3]s %[4]s
    ELSE %[5]s END)`, v, utcPattern, op, instant, slow)
	}))
}

func compareFields(f datastore.Filter) (string, bool, error) {
	if hasNumericPathSegment(f.Field) || hasNumericPathSegment(f.RightField) {
		return "TRUE", false, nil
	}
	left, err := jsonbValueExpr(f.Field)
	if err != nil {
		return "", false, err
	}
	right, err := jsonbValueExpr(f.RightField)
	if err != nil {
		return "", false, err
	}
	op := sqlComparisonOp(f.SubOp)
	nullMatch := "FALSE"
	if f.SubOp == datastore.OpEq || f.SubOp == datastore.OpNe {
		nullMatch = "TRUE"
	}
	expr := fmt.Sprintf(`(CASE WHEN jsonb_typeof(%[1]s) <> jsonb_typeof(%[2]s) THEN FALSE
 WHEN jsonb_typeof(%[1]s)='string' THEN (%[1]s #>> '{}') COLLATE "C" %[3]s (%[2]s #>> '{}')
 WHEN jsonb_typeof(%[1]s) IN ('number','boolean') THEN %[1]s %[3]s %[2]s
 WHEN jsonb_typeof(%[1]s)='null' THEN %[4]s ELSE FALSE END)`, left, right, op, nullMatch)
	if f.SubOp == datastore.OpNe {
		expr = "NOT " + expr
	}
	base := "(" + left + " IS NOT NULL AND " + right + " IS NOT NULL AND " + expr + ")"
	leftParts := strings.Split(f.Field, ".")
	rightParts := strings.Split(f.RightField, ".")
	if len(leftParts) == 1 && len(rightParts) == 1 {
		return base, true, nil
	}
	guarded := wrapPrefixArrayGuard(wrapPrefixArrayGuard(base, leftParts), rightParts)
	return guarded, false, nil
}
