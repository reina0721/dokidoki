package driver

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func validateSQLiteGroupQuery(req datastore.GroupQuery) error {
	if err := validateFilter(req.Match); err != nil {
		return err
	}
	if err := validateFilter(req.PostMatch); err != nil {
		return err
	}
	if err := validateFilter(req.Having); err != nil {
		return err
	}
	if req.UnwindPath != "" {
		if err := datastore.ValidateFieldPath(req.UnwindPath); err != nil {
			return err
		}
	}
	for _, gf := range req.GroupBy {
		if err := datastore.ValidateFieldPath(gf); err != nil {
			return err
		}
	}
	for _, m := range req.Metrics {
		if m.As == "" {
			return fmt.Errorf("%w: group metric missing output alias", datastore.ErrInvalidQuery)
		}
		switch m.Func {
		case datastore.AggCount:
		case datastore.AggSum, datastore.AggMin, datastore.AggMax, datastore.AggAvg:
			if err := datastore.ValidateFieldPath(m.Field); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: unsupported group metric func %q", datastore.ErrInvalidQuery, m.Func)
		}
	}
	for _, sf := range req.Sort {
		if err := datastore.ValidateFieldPath(sf.Field); err != nil {
			return err
		}
	}
	if req.Skip < 0 || req.Limit < 0 {
		return fmt.Errorf("%w: skip and limit must be non-negative", datastore.ErrInvalidQuery)
	}
	return nil
}

func hasSQLiteNumericPathSegment(field string) bool {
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

type sqliteGroupAlias struct {
	colName    string
	familyCol  string // optional runtime family column ("1"=num, "2"=bool, "3"=text)
	fixedKind  string // "num" | "text" | "bool" | "" (runtime)
}

func decodeCanonicalScalarJSON(raw string) (any, error) {
	doc, err := datastore.UnmarshalCanonicalJSON([]byte(`{"v":` + raw + `}`))
	if err != nil {
		return nil, err
	}
	return doc["v"], nil
}

// executeSQLiteGroupPushdown compiles supported GroupQuery operations directly into
// SQLite GROUP BY + aggregate expressions without loading full _doc JSON rows into Go memory.
// Returns (rows, true, nil) on exact SQL pushdown, or (nil, false, nil) when a fallback
// condition (array unwind, uncompilable match, or heterogeneous/composite group/min/max values)
// requires Go EvaluateGroupQuery evaluation.
func executeSQLiteGroupPushdown(
	ctx context.Context,
	q sqlExecQuerier,
	meta *collectionMeta,
	req datastore.GroupQuery,
	nowMs int64,
) ([]datastore.Document, bool, error) {
	if req.UnwindPath != "" {
		return nil, false, nil
	}
	for _, gf := range req.GroupBy {
		if hasSQLiteNumericPathSegment(gf) {
			return nil, false, nil
		}
	}
	for _, m := range req.Metrics {
		if m.Func != datastore.AggCount && hasSQLiteNumericPathSegment(m.Field) {
			return nil, false, nil
		}
	}

	s := selectCandidates(meta, req.Match, nowMs)
	if s.recheck == "1" {
		return nil, false, nil
	}

	var badTerms []string
	if s.recheck != "" {
		badTerms = append(badTerms, "COALESCE(MAX(CASE WHEN ("+s.recheck+") THEN 1 ELSE 0 END), 0)")
	}

	var (
		groupByExprs []string
		cteCols      []string
		outColNames  []string
		nullCols     []string
	)
	aliases := map[string]sqliteGroupAlias{}

	for i, gf := range req.GroupBy {
		jsonAlias := fmt.Sprintf("_gj%d", i)
		valAlias := fmt.Sprintf("_gv%d", i)
		famAlias := fmt.Sprintf("_gf%d", i)

		if gf == "_id" && meta.PrimaryKey == "_id" {
			badTerms = append(badTerms, "COALESCE(MAX(CASE WHEN json_type(_doc, '$._id') IS NOT NULL AND json_type(_doc, '$._id') != 'text' THEN 1 ELSE 0 END), 0)")
			groupByExprs = append(groupByExprs, "_id")
			cteCols = append(cteCols,
				"json_quote(_id) AS "+jsonAlias,
				"_id AS "+valAlias,
				"3 AS "+famAlias,
			)
			outColNames = append(outColNames, jsonAlias)
			nullCols = append(nullCols, "NULL")
			aliases[gf] = sqliteGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "text"}
			if len(req.GroupBy) == 1 {
				aliases["_id"] = aliases[gf]
			}
			continue
		}

		if col, ok := meta.lookupProjectedColumn(gf); ok && !strings.Contains(gf, ".") {
			qCol := quoteIdent(col.ColumnName)
			typ, err := jsonTypeExpr(gf)
			if err != nil {
				return nil, false, nil
			}
			e, err := jsonExtractExpr(gf)
			if err != nil {
				return nil, false, nil
			}
			switch col.Type {
			case datastore.ColText:
				badTerms = append(badTerms, fmt.Sprintf("COALESCE(MAX(CASE WHEN %s IS NOT NULL AND %s NOT IN ('text','null') THEN 1 ELSE 0 END), 0)", typ, typ))
				groupByExprs = append(groupByExprs, qCol)
				cteCols = append(cteCols,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE json_quote(%s) END AS %s", qCol, qCol, jsonAlias),
					qCol+" AS "+valAlias,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN 0 ELSE 3 END AS %s", qCol, famAlias),
				)
				outColNames = append(outColNames, jsonAlias)
				nullCols = append(nullCols, "NULL")
				aliases[gf] = sqliteGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "text"}
				if len(req.GroupBy) == 1 {
					aliases["_id"] = aliases[gf]
				}
				continue
			case datastore.ColInt64:
				badTerms = append(badTerms, fmt.Sprintf("COALESCE(MAX(CASE WHEN (%s IS NOT NULL AND %s NOT IN ('integer','null')) OR typeof(%s) = 'real' THEN 1 ELSE 0 END), 0)", typ, typ, e))
				groupByExprs = append(groupByExprs, qCol)
				cteCols = append(cteCols,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE CAST(%s AS TEXT) END AS %s", qCol, qCol, jsonAlias),
					qCol+" AS "+valAlias,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN 0 ELSE 1 END AS %s", qCol, famAlias),
				)
				outColNames = append(outColNames, jsonAlias)
				nullCols = append(nullCols, "NULL")
				aliases[gf] = sqliteGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "num"}
				if len(req.GroupBy) == 1 {
					aliases["_id"] = aliases[gf]
				}
				continue
			case datastore.ColBool:
				badTerms = append(badTerms, fmt.Sprintf("COALESCE(MAX(CASE WHEN %s IS NOT NULL AND %s NOT IN ('true','false','null') THEN 1 ELSE 0 END), 0)", typ, typ))
				groupByExprs = append(groupByExprs, qCol)
				cteCols = append(cteCols,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL WHEN %s != 0 THEN 'true' ELSE 'false' END AS %s", qCol, qCol, jsonAlias),
					qCol+" AS "+valAlias,
					fmt.Sprintf("CASE WHEN %s IS NULL THEN 0 ELSE 2 END AS %s", qCol, famAlias),
				)
				outColNames = append(outColNames, jsonAlias)
				nullCols = append(nullCols, "NULL")
				aliases[gf] = sqliteGroupAlias{colName: valAlias, familyCol: famAlias, fixedKind: "bool"}
				if len(req.GroupBy) == 1 {
					aliases["_id"] = aliases[gf]
				}
				continue
			}
		}

		e, err := jsonExtractExpr(gf)
		if err != nil {
			return nil, false, nil
		}
		typ, err := jsonTypeExpr(gf)
		if err != nil {
			return nil, false, nil
		}
		badTerms = append(badTerms, fmt.Sprintf("COALESCE(MAX(CASE WHEN %s IN ('object','array') OR (%s = 'integer' AND typeof(%s) = 'real') THEN 1 ELSE 0 END), 0)", typ, typ, e))
		famExpr := fmt.Sprintf("CASE WHEN %s IS NULL OR %s = 'null' THEN 0 WHEN %s IN ('integer','real') THEN 1 WHEN %s IN ('true','false') THEN 2 ELSE 3 END", typ, typ, typ, typ)
		valExpr := fmt.Sprintf("CASE WHEN %s IS NULL OR %s = 'null' THEN NULL ELSE %s END", typ, typ, e)
		jsonExpr := fmt.Sprintf("CASE WHEN %s IS NULL OR %s = 'null' THEN NULL WHEN %s = 'true' THEN 'true' WHEN %s = 'false' THEN 'false' ELSE json_quote(%s) END", typ, typ, typ, typ, e)
		groupByExprs = append(groupByExprs, famExpr, valExpr)
		cteCols = append(cteCols,
			jsonExpr+" AS "+jsonAlias,
			valExpr+" AS "+valAlias,
			famExpr+" AS "+famAlias,
		)
		outColNames = append(outColNames, jsonAlias)
		nullCols = append(nullCols, "NULL")
		aliases[gf] = sqliteGroupAlias{colName: valAlias, familyCol: famAlias}
		if len(req.GroupBy) == 1 {
			aliases["_id"] = sqliteGroupAlias{colName: valAlias, familyCol: famAlias}
		}
	}

	type metricDecodeKind int
	const (
		decodeCount metricDecodeKind = iota
		decodeSum
		decodeAvg
		decodeMinMax
	)
	type metricSlot struct {
		as   string
		kind metricDecodeKind
	}
	metricSlots := make([]metricSlot, 0, len(req.Metrics))

	for j, m := range req.Metrics {
		switch m.Func {
		case datastore.AggCount:
			col := fmt.Sprintf("_mc%d", j)
			cteCols = append(cteCols, "COUNT(*) AS "+col)
			outColNames = append(outColNames, col)
			nullCols = append(nullCols, "0")
			metricSlots = append(metricSlots, metricSlot{as: m.As, kind: decodeCount})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = sqliteGroupAlias{colName: col, fixedKind: "num"}
			}

		case datastore.AggSum:
			e, err := jsonExtractExpr(m.Field)
			if err != nil {
				return nil, false, nil
			}
			typ, err := jsonTypeExpr(m.Field)
			if err != nil {
				return nil, false, nil
			}
			badTerms = append(badTerms, fmt.Sprintf("COALESCE(MAX(CASE WHEN %s = 'integer' AND typeof(%s) = 'real' THEN 1 ELSE 0 END), 0)", typ, e))
			colI := fmt.Sprintf("_msi%d", j)
			colF := fmt.Sprintf("_msf%d", j)
			colR := fmt.Sprintf("_msr%d", j)
			cteCols = append(cteCols,
				fmt.Sprintf("COALESCE(SUM(CASE WHEN %s = 'integer' THEN %s END), 0) AS %s", typ, e, colI),
				fmt.Sprintf("COALESCE(SUM(CASE WHEN %s IN ('integer','real') THEN CAST(%s AS REAL) END), 0.0) AS %s", typ, e, colF),
				fmt.Sprintf("COALESCE(MAX(CASE WHEN %s = 'real' THEN 1 ELSE 0 END), 0) AS %s", typ, colR),
			)
			outColNames = append(outColNames, colI, colF, colR)
			nullCols = append(nullCols, "0", "0.0", "0")
			metricSlots = append(metricSlots, metricSlot{as: m.As, kind: decodeSum})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = sqliteGroupAlias{colName: colF, fixedKind: "num"}
			}

		case datastore.AggAvg:
			e, err := jsonExtractExpr(m.Field)
			if err != nil {
				return nil, false, nil
			}
			typ, err := jsonTypeExpr(m.Field)
			if err != nil {
				return nil, false, nil
			}
			badTerms = append(badTerms, fmt.Sprintf("COALESCE(MAX(CASE WHEN %s = 'integer' AND typeof(%s) = 'real' THEN 1 ELSE 0 END), 0)", typ, e))
			col := fmt.Sprintf("_ma%d", j)
			cteCols = append(cteCols, fmt.Sprintf("COALESCE(AVG(CASE WHEN %s IS NOT NULL AND %s != 'null' THEN CASE WHEN %s IN ('integer','real') THEN CAST(%s AS REAL) ELSE 0.0 END END), 0.0) AS %s", typ, typ, typ, e, col))
			outColNames = append(outColNames, col)
			nullCols = append(nullCols, "0.0")
			metricSlots = append(metricSlots, metricSlot{as: m.As, kind: decodeAvg})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = sqliteGroupAlias{colName: col, fixedKind: "num"}
			}

		case datastore.AggMin, datastore.AggMax:
			e, err := jsonExtractExpr(m.Field)
			if err != nil {
				return nil, false, nil
			}
			typ, err := jsonTypeExpr(m.Field)
			if err != nil {
				return nil, false, nil
			}
			sqlFn := "MIN"
			if m.Func == datastore.AggMax {
				sqlFn = "MAX"
			}
			famExpr := fmt.Sprintf("CASE WHEN %s IN ('integer','real') THEN 1 WHEN %s IN ('true','false') THEN 2 WHEN %s = 'text' THEN 3 END", typ, typ, typ)
			badTerms = append(badTerms,
				fmt.Sprintf("COALESCE(MAX(CASE WHEN %s IN ('object','array') OR (%s = 'integer' AND typeof(%s) = 'real') THEN 1 ELSE 0 END), 0)", typ, typ, e),
				fmt.Sprintf("(CASE WHEN COUNT(DISTINCT %s) > 1 THEN 1 ELSE 0 END)", famExpr),
			)
			colFam := fmt.Sprintf("_mmf%d", j)
			colRaw := fmt.Sprintf("_mmv%d", j)
			colCmp := fmt.Sprintf("_mmc%d", j)
			aggVal := fmt.Sprintf("%s(CASE WHEN %s IS NOT NULL AND %s != 'null' THEN %s END)", sqlFn, typ, typ, e)
			cteCols = append(cteCols,
				fmt.Sprintf("MAX(%s) AS %s", famExpr, colFam),
				fmt.Sprintf("json_quote(%s) AS %s", aggVal, colRaw),
				aggVal+" AS "+colCmp,
			)
			outColNames = append(outColNames, colFam, colRaw)
			nullCols = append(nullCols, "NULL", "NULL")
			metricSlots = append(metricSlots, metricSlot{as: m.As, kind: decodeMinMax})
			if !strings.Contains(m.As, ".") {
				aliases[m.As] = sqliteGroupAlias{colName: colCmp, familyCol: colFam}
			}
		}
	}

	badExpr := "0"
	if len(badTerms) > 0 {
		badExpr = "(" + strings.Join(badTerms, " + ") + ")"
	}

	selectList := badExpr + " AS _bad"
	if len(cteCols) > 0 {
		selectList += ", " + strings.Join(cteCols, ", ")
	}

	cteBody := "SELECT " + selectList + s.source
	if len(groupByExprs) > 0 {
		cteBody += " GROUP BY " + strings.Join(groupByExprs, ", ")
	} else {
		cteBody += " GROUP BY (0=0)"
	}

	args := append([]any(nil), s.args...)
	havingSQL, havingArgs, havingPushed := compileSQLiteGroupHaving(req.Having, aliases)
	orderSQL, sortHomogProbes, orderPushed := compileSQLiteGroupOrder(req.Sort, aliases)

	canPushWindow := havingPushed && orderPushed
	var outerWhere []string
	outerWhere = append(outerWhere, "NOT EXISTS (SELECT 1 FROM grouped WHERE _bad != 0)")
	if len(sortHomogProbes) > 0 {
		for _, probe := range sortHomogProbes {
			outerWhere = append(outerWhere, "NOT ("+probe+")")
		}
	}
	if canPushWindow && havingSQL != "" {
		outerWhere = append(outerWhere, "("+havingSQL+")")
		args = append(args, havingArgs...)
	}

	dataSelect := "1 AS _dummy"
	outNames := "_dummy"
	nullSelect := "1 AS _dummy"
	if len(outColNames) > 0 {
		outNames = strings.Join(outColNames, ", ")
		dataSelect = outNames
		aliasedNulls := make([]string, len(outColNames))
		for k, colName := range outColNames {
			aliasedNulls[k] = nullCols[k] + " AS " + colName
		}
		nullSelect = strings.Join(aliasedNulls, ", ")
	}

	dataQuery := "SELECT " + dataSelect + " FROM grouped WHERE " + strings.Join(outerWhere, " AND ")
	if canPushWindow {
		if orderSQL != "" {
			dataQuery += " ORDER BY " + orderSQL
		}
		if req.Limit > 0 || req.Skip > 0 || orderSQL != "" {
			limit := req.Limit
			if limit <= 0 {
				limit = -1
			}
			dataQuery += " LIMIT ?"
			args = append(args, limit)
			if req.Skip > 0 {
				dataQuery += " OFFSET ?"
				args = append(args, req.Skip)
			}
		}
	}

	probeBranchConds := []string{"EXISTS (SELECT 1 FROM grouped WHERE _bad != 0)"}
	probeBranchConds = append(probeBranchConds, sortHomogProbes...)
	fullSQL := "WITH grouped AS MATERIALIZED (" + cteBody + "), " +
		"paged AS (SELECT ROW_NUMBER() OVER () AS _ord, " + outNames + " FROM (" + dataQuery + ")) " +
		"SELECT _fb, " + outNames + " FROM (" +
		"SELECT 1 AS _fb, 0 AS _ord, " + nullSelect + " FROM (SELECT 1) AS _one WHERE (" + strings.Join(probeBranchConds, " OR ") + ") " +
		"UNION ALL " +
		"SELECT 0 AS _fb, _ord, " + outNames + " FROM paged" +
		") ORDER BY _fb DESC, _ord ASC"

	rows, err := q.QueryContext(ctx, fullSQL, args...)
	if err != nil {
		return nil, false, mapSQLiteErr(err)
	}
	defer func() { _ = rows.Close() }() // Read-only aggregate cursor; rows.Err checks completion.

	var out []datastore.Document
	for rows.Next() {
		var fb int
		if len(outColNames) == 0 {
			var dummy int
			if err := rows.Scan(&fb, &dummy); err != nil {
				return nil, false, err
			}
			if fb != 0 {
				return nil, false, nil
			}
			out = append(out, datastore.Document{})
			continue
		}

		// Prepare scan destinations dynamically matching outColNames layout.
		groupRaws := make([]sql.NullString, len(req.GroupBy))
		sumInts := make([]int64, len(req.Metrics))
		sumFloats := make([]float64, len(req.Metrics))
		sumHasReals := make([]int64, len(req.Metrics))
		minMaxFams := make([]sql.NullInt64, len(req.Metrics))
		minMaxRaws := make([]sql.NullString, len(req.Metrics))

		dests := make([]any, 0, 1+len(outColNames))
		dests = append(dests, &fb)
		for i := range req.GroupBy {
			dests = append(dests, &groupRaws[i])
		}
		for j, slot := range metricSlots {
			switch slot.kind {
			case decodeCount:
				dests = append(dests, &sumInts[j])
			case decodeSum:
				dests = append(dests, &sumInts[j], &sumFloats[j], &sumHasReals[j])
			case decodeAvg:
				dests = append(dests, &sumFloats[j])
			case decodeMinMax:
				dests = append(dests, &minMaxFams[j], &minMaxRaws[j])
			}
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, false, err
		}
		if fb != 0 {
			return nil, false, nil
		}

		doc := datastore.Document{}
		var singleKeyVal any
		for i, gf := range req.GroupBy {
			var val any
			if groupRaws[i].Valid {
				decoded, decErr := decodeCanonicalScalarJSON(groupRaws[i].String)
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
		for j, slot := range metricSlots {
			switch slot.kind {
			case decodeCount:
				doc[slot.as] = sumInts[j]
			case decodeSum:
				if sumHasReals[j] != 0 {
					doc[slot.as] = sumFloats[j]
				} else {
					doc[slot.as] = sumInts[j]
				}
			case decodeAvg:
				doc[slot.as] = sumFloats[j]
			case decodeMinMax:
				if !minMaxFams[j].Valid || !minMaxRaws[j].Valid {
					doc[slot.as] = nil
				} else if minMaxFams[j].Int64 == 2 {
					doc[slot.as] = minMaxRaws[j].String == "1" || minMaxRaws[j].String == "'true'" || minMaxRaws[j].String == "true"
				} else {
					decoded, decErr := decodeCanonicalScalarJSON(minMaxRaws[j].String)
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
		return nil, false, mapSQLiteErr(err)
	}

	if !canPushWindow {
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

func compileSQLiteGroupHaving(f datastore.Filter, aliases map[string]sqliteGroupAlias) (string, []any, bool) {
	if f.IsEmpty() {
		return "", nil, true
	}
	switch f.Op {
	case datastore.OpAnd, datastore.OpOr:
		if len(f.Children) == 0 {
			return "1", nil, true
		}
		join := " AND "
		if f.Op == datastore.OpOr {
			join = " OR "
		}
		var parts []string
		var args []any
		for _, ch := range f.Children {
			sub, subArgs, ok := compileSQLiteGroupHaving(ch, aliases)
			if !ok {
				return "", nil, false
			}
			if sub != "" {
				parts = append(parts, "("+sub+")")
				args = append(args, subArgs...)
			}
		}
		return strings.Join(parts, join), args, true
	case datastore.OpNot:
		if f.Sub == nil {
			return "1", nil, true
		}
		sub, subArgs, ok := compileSQLiteGroupHaving(*f.Sub, aliases)
		if !ok {
			return "", nil, false
		}
		return "NOT COALESCE((" + sub + "), 0)", subArgs, true
	case datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		al, ok := aliases[f.Field]
		if !ok {
			return "", nil, false
		}
		if f.Value == nil {
			if f.Op == datastore.OpEq {
				return al.colName + " IS NULL", nil, true
			}
			if f.Op == datastore.OpNe {
				return al.colName + " IS NOT NULL", nil, true
			}
			return "0", nil, true
		}
		if f.Op == datastore.OpNe {
			eqSQL, eqArgs, ok := compileSQLiteGroupHaving(datastore.Eq(f.Field, f.Value), aliases)
			if !ok {
				return "", nil, false
			}
			return "NOT COALESCE((" + eqSQL + "), 0)", eqArgs, true
		}
		op := sqlCmpOp(f.Op)
		if b, isBool := f.Value.(bool); isBool {
			bv := int64(0)
			if b {
				bv = 1
			}
			if al.fixedKind == "bool" {
				return al.colName + " IS NOT NULL AND " + al.colName + " " + op + " ?", []any{bv}, true
			}
			if al.familyCol != "" {
				return al.familyCol + " = 2 AND " + al.colName + " " + op + " ?", []any{bv}, true
			}
			return "", nil, false
		}
		bind, ok := normalizeSQLBindScalar(f.Value)
		if !ok {
			return "", nil, false
		}
		switch bind.(type) {
		case string:
			if al.fixedKind == "text" {
				return al.colName + " IS NOT NULL AND " + al.colName + " " + op + " ?", []any{bind}, true
			}
			if al.familyCol != "" {
				return al.familyCol + " = 3 AND " + al.colName + " " + op + " ?", []any{bind}, true
			}
			return "", nil, false
		case int64, float64:
			if al.fixedKind == "num" {
				return al.colName + " IS NOT NULL AND " + al.colName + " " + op + " ?", []any{bind}, true
			}
			if al.familyCol != "" {
				return al.familyCol + " = 1 AND CAST(" + al.colName + " AS REAL) " + op + " ?", []any{bind}, true
			}
			return "", nil, false
		}
		return "", nil, false
	default:
		return "", nil, false
	}
}

func compileSQLiteGroupOrder(sortFields []datastore.SortField, aliases map[string]sqliteGroupAlias) (string, []string, bool) {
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
		dir := " ASC"
		if sf.Desc {
			dir = " DESC"
		}
		terms = append(terms, al.colName+dir)
		if al.fixedKind == "" && al.familyCol != "" {
			// Ensure mixed scalar types across groups on a sorted group/min/max field fall back cleanly.
			homogProbes = append(homogProbes, "(SELECT COUNT(DISTINCT NULLIF("+al.familyCol+", 0)) FROM grouped) > 1")
		}
	}
	// Deterministic tie-breaker across all group keys when sorting with LIMIT/OFFSET.
	seenGV := map[string]bool{}
	for _, sf := range sortFields {
		if al, ok := aliases[sf.Field]; ok {
			seenGV[al.colName] = true
		}
	}
	for i := 0; ; i++ {
		gv := "_gv" + strconv.Itoa(i)
		found := false
		for _, a := range aliases {
			if a.colName == gv {
				found = true
				break
			}
		}
		if !found {
			break
		}
		if !seenGV[gv] {
			terms = append(terms, gv+" ASC")
		}
	}
	return strings.Join(terms, ", "), homogProbes, true
}
