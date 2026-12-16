package driver

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type pgGroupAlias struct {
	colName   string
	familyCol string // optional runtime family column ("1"=num, "2"=bool, "3"=text)
	fixedKind string // "num" | "text" | "bool" | "jsonb"
}

type pgMetricDecodeKind int

const (
	pgDecodeCount pgMetricDecodeKind = iota
	pgDecodeSum
	pgDecodeAvg
	pgDecodeMinMax
)

type pgMetricSlot struct {
	as   string
	kind pgMetricDecodeKind
}

type compiledPGGroupPlan struct {
	sql             string
	args            []any
	outColCount     int
	metricSlots     []pgMetricSlot
	windowPushed    bool
}

func decodePGCanonicalScalarJSON(raw string) (any, error) {
	doc, err := datastore.UnmarshalCanonicalJSON([]byte(`{"v":` + raw + `}`))
	if err != nil {
		return nil, err
	}
	return doc["v"], nil
}

// buildPGGroupSQL compiles a GroupQuery into a single-snapshot PostgreSQL GROUP BY query
// when Match is exact, UnwindPath is empty, and all paths avoid numeric array indexing.
// Returns (plan, true, nil) when SQL pushdown applies, or (_, false, nil) for Go fallback.
func buildPGGroupSQL(meta *collectionMeta, compiled CompiledWhere, req datastore.GroupQuery) (compiledPGGroupPlan, bool, error) {
	if !compiled.Exact || req.UnwindPath != "" || meta == nil {
		return compiledPGGroupPlan{}, false, nil
	}
	for _, gf := range req.GroupBy {
		if hasNumericPathSegment(gf) {
			return compiledPGGroupPlan{}, false, nil
		}
	}
	for _, m := range req.Metrics {
		if m.Func != datastore.AggCount && hasNumericPathSegment(m.Field) {
			return compiledPGGroupPlan{}, false, nil
		}
	}

	var (
		badTerms     []string
		groupByExprs []string
		cteCols      []string
		outColNames  []string
		nullCols     []string
	)
	aliases := map[string]pgGroupAlias{}

	for i, gf := range req.GroupBy {
		jsonAlias := fmt.Sprintf("_gj%d", i)
		valAlias := fmt.Sprintf("_gv%d", i)
		famAlias := fmt.Sprintf("_gf%d", i)

		if gf == "_id" && meta.primaryKey == "_id" {
			groupByExprs = append(groupByExprs, `"_id"`)
			cteCols = append(cteCols,
				`to_json("_id")::text AS `+jsonAlias,
				`"_id" AS `+valAlias,
				`3 AS `+famAlias,
			)
			outColNames = append(outColNames, jsonAlias)
			nullCols = append(nullCols, "NULL::text")
			aliases[gf] = pgGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "text"}
			if len(req.GroupBy) == 1 {
				aliases["_id"] = aliases[gf]
			}
			continue
		}

		if col, ok := meta.lookupProjectedColumn(gf); ok && !strings.Contains(gf, ".") {
			qCol := QuoteIdent(col.ColumnName)
			valExpr, err := jsonbValueExpr(gf)
			if err != nil {
				return compiledPGGroupPlan{}, false, err
			}
			switch col.Type {
			case datastore.ColText:
				badTerms = append(badTerms, fmt.Sprintf("COALESCE(BOOL_OR(%s IS NOT NULL AND jsonb_typeof(%s) NOT IN ('string','null')), FALSE)", valExpr, valExpr))
				groupByExprs = append(groupByExprs, qCol)
				cteCols = append(cteCols,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE to_json(%s)::text END AS %s", qCol, qCol, jsonAlias),
					qCol+" AS "+valAlias,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN 0 ELSE 3 END AS %s", qCol, famAlias),
				)
				outColNames = append(outColNames, jsonAlias)
				nullCols = append(nullCols, "NULL::text")
				aliases[gf] = pgGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "text"}
				if len(req.GroupBy) == 1 {
					aliases["_id"] = aliases[gf]
				}
				continue
			case datastore.ColInt64:
				badTerms = append(badTerms, fmt.Sprintf("COALESCE(BOOL_OR(%s IS NOT NULL AND (jsonb_typeof(%s) NOT IN ('number','null') OR (%s #>> '{}') ~ '[.eE]')), FALSE)", valExpr, valExpr, valExpr))
				groupByExprs = append(groupByExprs, qCol)
				cteCols = append(cteCols,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE (%s)::text END AS %s", qCol, qCol, jsonAlias),
					qCol+" AS "+valAlias,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN 0 ELSE 1 END AS %s", qCol, famAlias),
				)
				outColNames = append(outColNames, jsonAlias)
				nullCols = append(nullCols, "NULL::text")
				aliases[gf] = pgGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "num"}
				if len(req.GroupBy) == 1 {
					aliases["_id"] = aliases[gf]
				}
				continue
			case datastore.ColBool:
				badTerms = append(badTerms, fmt.Sprintf("COALESCE(BOOL_OR(%s IS NOT NULL AND jsonb_typeof(%s) NOT IN ('boolean','null')), FALSE)", valExpr, valExpr))
				groupByExprs = append(groupByExprs, qCol)
				cteCols = append(cteCols,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL WHEN %s THEN 'true' ELSE 'false' END AS %s", qCol, qCol, jsonAlias),
					qCol+" AS "+valAlias,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN 0 ELSE 2 END AS %s", qCol, famAlias),
				)
				outColNames = append(outColNames, jsonAlias)
				nullCols = append(nullCols, "NULL::text")
				aliases[gf] = pgGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "bool"}
				if len(req.GroupBy) == 1 {
					aliases["_id"] = aliases[gf]
				}
				continue
			}
		}

		valExpr, err := jsonbValueExpr(gf)
		if err != nil {
			return compiledPGGroupPlan{}, false, err
		}
		badTerms = append(badTerms, fmt.Sprintf("COALESCE(BOOL_OR(jsonb_typeof(%s) IN ('object','array')), FALSE)", valExpr))
		normExpr := fmt.Sprintf("NULLIF(%s, 'null'::jsonb)", valExpr)
		famExpr := fmt.Sprintf("CASE jsonb_typeof(%s) WHEN 'number' THEN 1 WHEN 'boolean' THEN 2 WHEN 'string' THEN 3 ELSE 0 END", normExpr)
		groupByExprs = append(groupByExprs, normExpr)
		cteCols = append(cteCols,
			normExpr+"::text AS "+jsonAlias,
			normExpr+" AS "+valAlias,
			famExpr+" AS "+famAlias,
		)
		outColNames = append(outColNames, jsonAlias)
		nullCols = append(nullCols, "NULL::text")
		aliases[gf] = pgGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "jsonb"}
		if len(req.GroupBy) == 1 {
			aliases["_id"] = pgGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "jsonb"}
		}
	}

	metricSlots := make([]pgMetricSlot, 0, len(req.Metrics))
	for j, m := range req.Metrics {
		switch m.Func {
		case datastore.AggCount:
			col := fmt.Sprintf("_mc%d", j)
			cteCols = append(cteCols, "COUNT(*)::bigint AS "+col)
			outColNames = append(outColNames, col)
			nullCols = append(nullCols, "0::bigint")
			metricSlots = append(metricSlots, pgMetricSlot{as: m.As, kind: pgDecodeCount})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = pgGroupAlias{colName: col, fixedKind: "num"}
			}

		case datastore.AggSum:
			v, err := jsonbValueExpr(m.Field)
			if err != nil {
				return compiledPGGroupPlan{}, false, err
			}
			colTxt := fmt.Sprintf("_mst%d", j)
			colFlt := fmt.Sprintf("_msf%d", j)
			colNum := fmt.Sprintf("_msn%d", j)
			numSum := fmt.Sprintf("COALESCE(SUM(CASE WHEN jsonb_typeof(%s) = 'number' THEN (%s #>> '{}')::numeric END), 0)", v, v)
			cteCols = append(cteCols,
				numSum+"::text AS "+colTxt,
				fmt.Sprintf("COALESCE(BOOL_OR(jsonb_typeof(%s) = 'number' AND (%s #>> '{}') ~ '[.eE]'), FALSE) AS %s", v, v, colFlt),
				numSum+" AS "+colNum,
			)
			outColNames = append(outColNames, colTxt, colFlt)
			nullCols = append(nullCols, "'0'::text", "FALSE")
			metricSlots = append(metricSlots, pgMetricSlot{as: m.As, kind: pgDecodeSum})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = pgGroupAlias{colName: colNum, fixedKind: "num"}
			}

		case datastore.AggAvg:
			v, err := jsonbValueExpr(m.Field)
			if err != nil {
				return compiledPGGroupPlan{}, false, err
			}
			col := fmt.Sprintf("_ma%d", j)
			cteCols = append(cteCols, fmt.Sprintf("COALESCE(AVG(CASE WHEN %s IS NOT NULL AND jsonb_typeof(%s) != 'null' THEN CASE WHEN jsonb_typeof(%s) = 'number' THEN (%s #>> '{}')::double precision ELSE 0.0 END END), 0.0)::double precision AS %s", v, v, v, v, col))
			outColNames = append(outColNames, col)
			nullCols = append(nullCols, "0.0::double precision")
			metricSlots = append(metricSlots, pgMetricSlot{as: m.As, kind: pgDecodeAvg})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = pgGroupAlias{colName: col, fixedKind: "num"}
			}

		case datastore.AggMin, datastore.AggMax:
			v, err := jsonbValueExpr(m.Field)
			if err != nil {
				return compiledPGGroupPlan{}, false, err
			}
			sqlFn := "MIN"
			if m.Func == datastore.AggMax {
				sqlFn = "MAX"
			}
			famExpr := fmt.Sprintf("CASE jsonb_typeof(%s) WHEN 'number' THEN 1 WHEN 'boolean' THEN 2 WHEN 'string' THEN 3 END", v)
			badTerms = append(badTerms,
				fmt.Sprintf("COALESCE(BOOL_OR(jsonb_typeof(%s) IN ('object','array')), FALSE)", v),
				fmt.Sprintf("(COUNT(DISTINCT %s) > 1)", famExpr),
			)
			colFam := fmt.Sprintf("_mmf%d", j)
			colRaw := fmt.Sprintf("_mmv%d", j)
			colCmp := fmt.Sprintf("_mmc%d", j)
			aggJSONB := fmt.Sprintf(
				`CASE MAX(%[1]s) `+
					`WHEN 1 THEN %[2]s(CASE WHEN jsonb_typeof(%[3]s) = 'number' THEN %[3]s END) `+
					`WHEN 2 THEN %[2]s(CASE WHEN jsonb_typeof(%[3]s) = 'boolean' THEN %[3]s END) `+
					`WHEN 3 THEN to_jsonb(%[2]s((CASE WHEN jsonb_typeof(%[3]s) = 'string' THEN (%[3]s #>> '{}') END) COLLATE "C")) `+
					`END`,
				famExpr, sqlFn, v,
			)
			cteCols = append(cteCols,
				fmt.Sprintf("MAX(%s) AS %s", famExpr, colFam),
				"("+aggJSONB+")::text AS "+colRaw,
				"("+aggJSONB+") AS "+colCmp,
			)
			outColNames = append(outColNames, colRaw)
			nullCols = append(nullCols, "NULL::text")
			metricSlots = append(metricSlots, pgMetricSlot{as: m.As, kind: pgDecodeMinMax})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = pgGroupAlias{colName: colCmp, familyCol: colFam, fixedKind: "jsonb"}
			}
		}
	}

	badExpr := "FALSE"
	if len(badTerms) > 0 {
		badExpr = "(" + strings.Join(badTerms, " OR ") + ")"
	}

	selectList := badExpr + " AS _bad"
	if len(cteCols) > 0 {
		selectList += ", " + strings.Join(cteCols, ", ")
	}

	cteBody := fmt.Sprintf("SELECT %s FROM %s WHERE %s", selectList, QuoteIdent(meta.tableName), compiled.SQL)
	if len(groupByExprs) > 0 {
		cteBody += " GROUP BY " + strings.Join(groupByExprs, ", ")
	} else {
		cteBody += " GROUP BY (0=0)"
	}

	args := append([]any(nil), compiled.Args...)
	havingSQL, havingArgs, havingPushed := compilePGGroupHaving(req.Having, aliases, len(args))
	orderSQL, sortHomogProbes, orderPushed := compilePGGroupOrder(req.Sort, aliases)

	canPushWindow := havingPushed && orderPushed
	var outerWhere []string
	outerWhere = append(outerWhere, "NOT EXISTS (SELECT 1 FROM grouped WHERE _bad)")
	for _, probe := range sortHomogProbes {
		outerWhere = append(outerWhere, "NOT ("+probe+")")
	}
	if canPushWindow && havingSQL != "" {
		outerWhere = append(outerWhere, "("+havingSQL+")")
		args = append(args, havingArgs...)
	}

	outSelect := "1::int AS _dummy"
	outNames := "_dummy"
	nullSelect := "1::int AS _dummy"
	if len(outColNames) > 0 {
		outSelect = strings.Join(outColNames, ", ")
		outNames = outSelect
		aliasedNulls := make([]string, len(outColNames))
		for k, colName := range outColNames {
			aliasedNulls[k] = nullCols[k] + " AS " + colName
		}
		nullSelect = strings.Join(aliasedNulls, ", ")
	}

	dataQuery := "SELECT " + outSelect + " FROM grouped WHERE " + strings.Join(outerWhere, " AND ")
	if canPushWindow {
		if orderSQL != "" {
			dataQuery += " ORDER BY " + orderSQL
		}
		if req.Limit > 0 {
			args = append(args, req.Limit)
			dataQuery += fmt.Sprintf(" LIMIT $%d", len(args))
		}
		if req.Skip > 0 {
			args = append(args, req.Skip)
			dataQuery += fmt.Sprintf(" OFFSET $%d", len(args))
		}
	}

	probeBranchConds := []string{"EXISTS (SELECT 1 FROM grouped WHERE _bad)"}
	probeBranchConds = append(probeBranchConds, sortHomogProbes...)
	fullSQL := "WITH grouped AS MATERIALIZED (" + cteBody + "), " +
		"paged AS (SELECT ROW_NUMBER() OVER () AS _ord, " + outNames + " FROM (" + dataQuery + ") _d) " +
		"SELECT _fb, " + outNames + " FROM (" +
		"SELECT TRUE AS _fb, 0::bigint AS _ord, " + nullSelect + " FROM (SELECT 1) AS _one WHERE (" + strings.Join(probeBranchConds, " OR ") + ") " +
		"UNION ALL " +
		"SELECT FALSE AS _fb, _ord, " + outNames + " FROM paged" +
		") _u ORDER BY _fb DESC, _ord ASC"

	return compiledPGGroupPlan{
		sql:          fullSQL,
		args:         args,
		outColCount:  len(outColNames),
		metricSlots:  metricSlots,
		windowPushed: canPushWindow,
	}, true, nil
}

func (c *collection) executePGGroupPushdown(
	ctx context.Context,
	r queryRunner,
	meta *collectionMeta,
	compiled CompiledWhere,
	req datastore.GroupQuery,
) ([]datastore.Document, bool, error) {
	plan, ok, err := buildPGGroupSQL(meta, compiled, req)
	if err != nil || !ok {
		return nil, false, err
	}

	rows, err := r.Query(ctx, plan.sql, plan.args...)
	if err != nil {
		return nil, false, MapPgError(err)
	}
	defer rows.Close()

	var out []datastore.Document
	for rows.Next() {
		var fb bool
		if plan.outColCount == 0 {
			var dummy int
			if err := rows.Scan(&fb, &dummy); err != nil {
				return nil, false, MapPgError(err)
			}
			if fb {
				return nil, false, nil
			}
			out = append(out, datastore.Document{})
			continue
		}

		groupPtrs := make([]*string, len(req.GroupBy))
		counts := make([]int64, len(req.Metrics))
		sumTxts := make([]string, len(req.Metrics))
		sumIsFloats := make([]bool, len(req.Metrics))
		avgs := make([]float64, len(req.Metrics))
		minMaxPtrs := make([]*string, len(req.Metrics))

		dests := make([]any, 0, 1+plan.outColCount)
		dests = append(dests, &fb)
		for i := range req.GroupBy {
			dests = append(dests, &groupPtrs[i])
		}
		for j, slot := range plan.metricSlots {
			switch slot.kind {
			case pgDecodeCount:
				dests = append(dests, &counts[j])
			case pgDecodeSum:
				dests = append(dests, &sumTxts[j], &sumIsFloats[j])
			case pgDecodeAvg:
				dests = append(dests, &avgs[j])
			case pgDecodeMinMax:
				dests = append(dests, &minMaxPtrs[j])
			}
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, false, MapPgError(err)
		}
		if fb {
			return nil, false, nil
		}

		doc := datastore.Document{}
		var singleKeyVal any
		for i, gf := range req.GroupBy {
			var val any
			if groupPtrs[i] != nil {
				decoded, decErr := decodePGCanonicalScalarJSON(*groupPtrs[i])
				if decErr != nil {
					return nil, false, decErr
				}
				val = decoded
			}
			datastore.SetPath(doc, gf, val)
			if i == 0 {
				singleKeyVal = val
			}
		}
		if len(req.GroupBy) == 1 {
			doc["_id"] = singleKeyVal
		}
		for j, slot := range plan.metricSlots {
			switch slot.kind {
			case pgDecodeCount:
				doc[slot.as] = counts[j]
			case pgDecodeSum:
				if sumIsFloats[j] {
					f, fErr := strconv.ParseFloat(sumTxts[j], 64)
					if fErr != nil {
						return nil, false, fErr
					}
					doc[slot.as] = f
				} else if n, iErr := strconv.ParseInt(sumTxts[j], 10, 64); iErr == nil {
					doc[slot.as] = n
				} else {
					f, fErr := strconv.ParseFloat(sumTxts[j], 64)
					if fErr != nil {
						return nil, false, fErr
					}
					doc[slot.as] = f
				}
			case pgDecodeAvg:
				doc[slot.as] = avgs[j]
			case pgDecodeMinMax:
				if minMaxPtrs[j] == nil {
					doc[slot.as] = nil
				} else {
					decoded, decErr := decodePGCanonicalScalarJSON(*minMaxPtrs[j])
					if decErr != nil {
						return nil, false, decErr
					}
					doc[slot.as] = decoded
				}
			}
		}
		out = append(out, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, false, MapPgError(err)
	}

	if !plan.windowPushed {
		if !req.Having.IsEmpty() {
			filtered := make([]datastore.Document, 0, len(out))
			for _, d := range out {
				ok, err := datastore.MatchFilter(d, req.Having)
				if err != nil {
					return nil, false, err
				}
				if ok {
					filtered = append(filtered, d)
				}
			}
			out = filtered
		}
		datastore.SortDocs(out, req.Sort)
		if req.Skip > 0 {
			if int(req.Skip) >= len(out) {
				return nil, true, nil
			}
			out = out[req.Skip:]
		}
		if req.Limit > 0 && int(req.Limit) < len(out) {
			out = out[:req.Limit]
		}
	}
	return out, true, nil
}

func compilePGGroupHaving(f datastore.Filter, aliases map[string]pgGroupAlias, argOffset int) (string, []any, bool) {
	if f.IsEmpty() {
		return "", nil, true
	}
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", argOffset+len(args))
	}
	var rec func(datastore.Filter) (string, bool)
	rec = func(cur datastore.Filter) (string, bool) {
		if cur.IsEmpty() {
			return "TRUE", true
		}
		switch cur.Op {
		case datastore.OpAnd, datastore.OpOr:
			if len(cur.Children) == 0 {
				return "TRUE", true
			}
			join := " AND "
			if cur.Op == datastore.OpOr {
				join = " OR "
			}
			var parts []string
			for _, ch := range cur.Children {
				sub, ok := rec(ch)
				if !ok {
					return "", false
				}
				parts = append(parts, "("+sub+")")
			}
			return strings.Join(parts, join), true
		case datastore.OpNot:
			if cur.Sub == nil {
				return "TRUE", true
			}
			sub, ok := rec(*cur.Sub)
			if !ok {
				return "", false
			}
			return "NOT COALESCE((" + sub + "), FALSE)", true
		case datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
			al, ok := aliases[cur.Field]
			if !ok {
				return "", false
			}
			if cur.Value == nil {
				if cur.Op == datastore.OpEq {
					return al.colName + " IS NULL", true
				}
				if cur.Op == datastore.OpNe {
					return al.colName + " IS NOT NULL", true
				}
				return "FALSE", true
			}
			if cur.Op == datastore.OpNe {
				eqSQL, ok := rec(datastore.Eq(cur.Field, cur.Value))
				if !ok {
					return "", false
				}
				return "NOT COALESCE((" + eqSQL + "), FALSE)", true
			}
			op := sqlComparisonOp(cur.Op)
			if b, isBool := cur.Value.(bool); isBool {
				switch al.fixedKind {
				case "bool":
					return al.colName + " IS NOT NULL AND " + al.colName + " " + op + " " + addArg(b), true
				case "jsonb":
					return "jsonb_typeof(" + al.colName + ") = 'boolean' AND " + al.colName + " " + op + " " + addArg(fmt.Sprint(b)) + "::jsonb", true
				default:
					return "", false
				}
			}
			if s, isStr := cur.Value.(string); isStr {
				switch al.fixedKind {
				case "text":
					return al.colName + ` IS NOT NULL AND ` + al.colName + ` COLLATE "C" ` + op + " " + addArg(s), true
				case "jsonb":
					return "jsonb_typeof(" + al.colName + ") = 'string' AND (" + al.colName + ` #>> '{}') COLLATE "C" ` + op + " " + addArg(s), true
				default:
					return "", false
				}
			}
			if n, isNum := formatNumericLiteral(cur.Value); isNum {
				switch al.fixedKind {
				case "num":
					return al.colName + " IS NOT NULL AND (" + al.colName + ")::numeric " + op + " (" + addArg(n) + ")::numeric", true
				case "jsonb":
					return "jsonb_typeof(" + al.colName + ") = 'number' AND (" + al.colName + " #>> '{}')::numeric " + op + " (" + addArg(n) + ")::numeric", true
				default:
					return "", false
				}
			}
			return "", false
		default:
			return "", false
		}
	}
	sql, ok := rec(f)
	if !ok {
		return "", nil, false
	}
	return sql, args, true
}

func compilePGGroupOrder(sortFields []datastore.SortField, aliases map[string]pgGroupAlias) (string, []string, bool) {
	if len(sortFields) == 0 {
		return "", nil, true
	}
	var terms []string
	var homogProbes []string
	for _, sf := range sortFields {
		al, ok := aliases[sf.Field]
		if !ok {
			return "", nil, false
		}
		dir := " ASC NULLS FIRST"
		if sf.Desc {
			dir = " DESC NULLS LAST"
		}
		switch al.fixedKind {
		case "text":
			terms = append(terms, al.colName+` COLLATE "C"`+dir)
		case "num", "bool":
			terms = append(terms, al.colName+dir)
		case "jsonb":
			terms = append(terms,
				"CASE WHEN jsonb_typeof("+al.colName+") IN ('number','boolean') THEN "+al.colName+" END"+dir,
				"CASE WHEN jsonb_typeof("+al.colName+") = 'string' THEN ("+al.colName+` #>> '{}') END COLLATE "C"`+dir,
			)
			if al.familyCol != "" {
				homogProbes = append(homogProbes, "(SELECT COUNT(DISTINCT NULLIF("+al.familyCol+", 0)) FROM grouped) > 1")
			}
		default:
			return "", nil, false
		}
	}
	seenGV := map[string]bool{}
	for _, sf := range sortFields {
		if al, ok := aliases[sf.Field]; ok {
			seenGV[al.colName] = true
		}
	}
	for i := 0; ; i++ {
		gv := "_gv" + strconv.Itoa(i)
		var matched *pgGroupAlias
		for _, a := range aliases {
			if a.colName == gv {
				cp := a
				matched = &cp
				break
			}
		}
		if matched == nil {
			break
		}
		if seenGV[gv] {
			continue
		}
		if matched.fixedKind == "text" {
			terms = append(terms, gv+` COLLATE "C" ASC NULLS FIRST`)
		} else {
			terms = append(terms, gv+" ASC NULLS FIRST")
		}
	}
	return strings.Join(terms, ", "), homogProbes, true
}
