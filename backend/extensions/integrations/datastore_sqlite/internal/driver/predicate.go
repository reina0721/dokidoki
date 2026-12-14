package driver

import (
	"reflect"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// A predicate may admit additional candidates only if recheck is true for them.
// SQL pagination must first establish that no such candidate needs Go evaluation.
type predicate struct {
	where   string
	args    []any
	recheck string
}

func residual() predicate { return predicate{where: "1", recheck: "1"} }

func compilePushdownWhere(f datastore.Filter) predicate {
	return compilePushdownWhereWithPK(f, "_id")
}

func compilePushdownWhereWithPK(f datastore.Filter, pk string) predicate {
	return compilePushdownWhereWithMeta(f, &collectionMeta{PrimaryKey: pk})
}

func compilePushdownWhereWithMeta(f datastore.Filter, meta *collectionMeta) predicate {
	pk := "_id"
	if meta != nil && meta.PrimaryKey != "" {
		pk = meta.PrimaryKey
	}
	if f.IsEmpty() {
		return predicate{where: "1"}
	}
	switch f.Op {
	case datastore.OpAnd, datastore.OpOr:
		if len(f.Children) == 0 {
			return predicate{where: "1"}
		}
		var clauses, checks []string
		var args []any
		needGo := false
		join := " AND "
		if f.Op == datastore.OpOr {
			join = " OR "
		}
		for _, child := range f.Children {
			p := compilePushdownWhereWithMeta(child, meta)
			clauses = append(clauses, "("+p.where+")")
			args = append(args, p.args...)
			if p.recheck == "1" {
				needGo = true
			} else if p.recheck != "" {
				checks = append(checks, "("+p.recheck+")")
			}
		}
		if needGo {
			checks = []string{"1"}
		}
		return predicate{where: strings.Join(clauses, join), args: args, recheck: strings.Join(checks, " OR ")}
	case datastore.OpFieldCmp:
		return fieldComparison(f)
	}
	if col, hasProjected := meta.lookupProjectedColumn(f.Field); hasProjected {
		if p, ok := compileProjectedPredicate(f, col); ok {
			return p
		}
	}
	// Primary-key fast path for _id equality/membership inside arbitrary compound filters.
	if f.Field == "_id" && pk == "_id" {
		switch f.Op {
		case datastore.OpEq:
			if id, ok := f.Value.(string); ok {
				return predicate{where: "_id = ? AND json_type(_doc, '$._id') = 'text'", args: []any{id}}
			}
		case datastore.OpIn:
			if len(f.Values) == 0 {
				return predicate{where: "0"}
			}
			if len(f.Values) <= 500 {
				allStrings := true
				args := make([]any, 0, len(f.Values))
				for _, v := range f.Values {
					s, ok := v.(string)
					if !ok {
						allStrings = false
						break
					}
					args = append(args, s)
				}
				if allStrings {
					return predicate{
						where: "_id IN (" + strings.Repeat("?,", len(args)-1) + "?) AND json_type(_doc, '$._id') = 'text'",
						args:  args,
					}
				}
			}
		}
	}
	e, err := jsonExtractExpr(f.Field)
	if err != nil {
		return residual()
	}
	typ, err := jsonTypeExpr(f.Field)
	if err != nil {
		return residual()
	}
	guards, err := arrayGuardClauses(f.Field, f.Op != datastore.OpExists)
	if err != nil {
		return residual()
	}
	var p predicate
	switch f.Op {
	case datastore.OpExists:
		p.where = typ + " IS NULL"
		if want, _ := f.Value.(bool); want {
			p.where = typ + " IS NOT NULL"
		}
	case datastore.OpEq, datastore.OpNe, datastore.OpLt, datastore.OpLte, datastore.OpGt, datastore.OpGte:
		p = compareScalar(e, typ, f.Op, f.Value)
	case datastore.OpIn:
		p = membership(e, typ, f.Values)
	default:
		return residual()
	}
	if p.recheck == "1" {
		return p
	}
	if p.recheck != "" {
		guards = append(guards, p.recheck)
	}
	if len(guards) > 0 {
		p.recheck = strings.Join(guards, " OR ")
		p.where = "((" + p.where + ") OR " + p.recheck + ")"
	}
	switch f.Op {
	case datastore.OpEq, datastore.OpNe, datastore.OpLt, datastore.OpLte, datastore.OpGt, datastore.OpGte:
		if _, timestamp := f.Value.(time.Time); timestamp {
			// Check only matching candidates. Invalid but timestamp-shaped text
			// cannot satisfy the canonical Go timestamp comparator.
			base := "substr(" + e + ",1,19)"
			bad := "strftime('%Y-%m-%dT%H:%M:%S'," + base + ",'+0 seconds') IS NOT " + base + " OR substr(" + e + ",21,max(0,length(" + e + ")-21)) GLOB '*[^0-9]*'"
			extra := typ + "='text' AND (" + bad + ")"
			if p.recheck != "" {
				p.recheck = "(" + p.recheck + ") OR (" + extra + ")"
			} else {
				p.recheck = extra
			}
		}
	}
	return p
}

func membership(e, typ string, values []any) predicate {
	if len(values) == 0 {
		return predicate{where: "0"}
	}
	if len(values) > 500 {
		return residual()
	}
	args := make([]any, 0, len(values))
	for _, v := range values {
		bind, ok := normalizeSQLBindScalar(v)
		if !ok {
			return residual()
		}
		if len(args) > 0 && reflect.TypeOf(bind) != reflect.TypeOf(args[0]) {
			return residual()
		}
		args = append(args, bind)
	}
	return compareBound(e, typ, "IN ("+strings.Repeat("?,", len(args)-1)+"?)", args)
}

func compareScalar(e, typ string, op datastore.CmpOp, value any) predicate {
	if value == nil {
		switch op {
		case datastore.OpEq:
			return predicate{where: e + " IS NULL"}
		case datastore.OpNe:
			return predicate{where: e + " IS NOT NULL"}
		default:
			return predicate{where: "0"}
		}
	}
	if op == datastore.OpNe {
		p := compareScalar(e, typ, datastore.OpEq, value)
		p.where = "NOT COALESCE((" + p.where + "),0)"
		if p.recheck == "1" {
			return residual()
		}
		return p
	}
	if t, ok := value.(time.Time); ok {
		return timeComparison(e, typ, op, t)
	}
	operator := sqlCmpOp(op)
	if b, ok := value.(bool); ok {
		return predicate{where: typ + " IN ('true','false') AND " + e + " " + operator + " ?", args: []any{b}}
	}
	bind, ok := normalizeSQLBindScalar(value)
	if !ok {
		return residual()
	}
	return compareBound(e, typ, operator+" ?", []any{bind})
}

func compareBound(e, typ, suffix string, args []any) predicate {
	p := predicate{args: args}
	switch args[0].(type) {
	case string:
		p.where = typ + " = 'text'"
	case int64:
		p.where = typ + " = 'integer'"
		// SQLite returns unsigned integers beyond int64 as REAL. Go compares
		// mixed integer/float values after conversion, including rounding ties.
		p.recheck = "typeof(" + e + ") = 'real'"
	case float64:
		p.where = typ + " IN ('integer','real')"
		e = "CAST(" + e + " AS REAL)"
	default:
		return residual()
	}
	p.where += " AND " + e + " " + suffix
	return p
}

func fieldComparison(f datastore.Filter) predicate {
	left, err := jsonExtractExpr(f.Field)
	if err != nil {
		return residual()
	}
	right, err := jsonExtractExpr(f.RightField)
	if err != nil {
		return residual()
	}
	// Integer and text comparisons preserve order. Other pairs (including
	// booleans encoded by JSON1 as 0/1) retain the datastore comparison rules.
	lt, err := jsonTypeExpr(f.Field)
	if err != nil {
		return residual()
	}
	rt, err := jsonTypeExpr(f.RightField)
	if err != nil {
		return residual()
	}
	known := "(" + lt + " = " + rt + " AND (" + lt + " = 'text' OR (" + lt + " = 'integer' AND typeof(" + left + ")='integer' AND typeof(" + right + ")='integer')))"
	check := "(" + lt + " IS NOT NULL AND " + rt + " IS NOT NULL AND NOT " + known + ")"
	return predicate{where: "((" + left + " " + sqlCmpOp(f.SubOp) + " " + right + ") OR " + check + ")", recheck: check}
}

func timeComparison(e, typ string, op datastore.CmpOp, t time.Time) predicate {
	// Canonical UTC timestamps without the final Z sort correctly even when
	// only one side has a fraction. SQLite date functions round submilliseconds.
	key := strings.TrimSuffix(t.UTC().Format(time.RFC3339Nano), "Z")
	if t.UTC().Year() < 0 || t.UTC().Year() > 9999 {
		return residual()
	}
	whole := e + " GLOB '????-??-??T??:??:??Z'"
	fraction := "(" + e + " GLOB '????-??-??T??:??:??.*[1-9]Z' AND length(" + e + ") BETWEEN 22 AND 30)"
	// Offsets, millisecond numbers, and noncanonical strings must remain
	// candidates because MatchFilter accepts several timestamp encodings.
	unusual := "(" + typ + " IS NOT NULL AND " + typ + " != 'null' AND NOT (" + whole + " OR " + fraction + "))"
	return predicate{
		where: "rtrim(" + e + ",'Z') " + sqlCmpOp(op) + " ?",
		args:  []any{key}, recheck: unusual,
	}
}
