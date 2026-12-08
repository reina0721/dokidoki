package driver

import (
	"context"
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// JSONB orders numbers numerically. Text uses byte ordering, independent of database locale.
// Mixed types, containers, offset timestamps, and array-traversing paths fall back to the
// contract's Go comparison via lightweight EXISTS homogeneity probes instead of full-table
// WindowAgg scans so ORDER BY ... LIMIT retains index/Top-N execution plans.
func orderSQL(fields []datastore.SortField, claim bool) (order string, sortProbes []sortFieldProbe, fallbackOnly bool, err error) {
	var terms []string
	for _, sf := range fields {
		dir := " ASC NULLS FIRST"
		if sf.Desc {
			dir = " DESC NULLS LAST"
		}
		if sf.Field == "_id" {
			terms = append(terms, `"_id" COLLATE "C"`+dir)
			continue
		}
		if !claim && hasNumericPathSegment(sf.Field) {
			return "", nil, true, nil
		}
		v, err := jsonbValueExpr(sf.Field)
		if err != nil {
			return "", nil, false, err
		}
		txt, err := jsonbTextExpr(sf.Field)
		if err != nil {
			return "", nil, false, err
		}
		// Canonical UTC RFC3339 timestamps strip terminal Z (and trailing fractional zeros)
		// so whole seconds sort strictly before fractional seconds on both claim and Find paths.
		normTxt := fmt.Sprintf(
			`CASE WHEN %[1]s ~ %[2]s THEN (CASE WHEN length(%[1]s)=20 THEN left(%[1]s,-1) ELSE rtrim(rtrim(left(%[1]s,-1),'0'),'.') END) ELSE %[1]s END`,
			txt, utcPattern,
		)
		if !claim {
			sortProbes = append(sortProbes, sortFieldProbe{
				field:   sf.Field,
				valExpr: v,
				txtExpr: txt,
			})
		}
		terms = append(terms, "CASE WHEN jsonb_typeof("+v+") IN ('number','boolean') THEN "+v+" END"+dir,
			"CASE WHEN jsonb_typeof("+v+")='string' THEN "+normTxt+` END COLLATE "C"`+dir)
	}
	if len(fields) > 0 || claim {
		terms = append(terms, `"_id" COLLATE "C" ASC`)
	}
	if len(terms) > 0 {
		order = " ORDER BY " + strings.Join(terms, ", ")
	}
	return order, sortProbes, false, nil
}

type sortFieldProbe struct {
	field   string
	valExpr string
	txtExpr string
}

func buildSortHomogeneityProbe(quotedTable, whereSQL string, probes []sortFieldProbe) string {
	if len(probes) == 0 {
		return ""
	}
	var conds []string
	for _, p := range probes {
		var badTerms []string
		badTerms = append(badTerms,
			"jsonb_typeof("+p.valExpr+") IN ('array','object')",
			"(jsonb_typeof("+p.valExpr+")='string' AND "+p.txtExpr+" ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T.*[+-][0-9]{2}:[0-9]{2}$')",
		)
		parts := strings.Split(p.field, ".")
		for i := 1; i < len(parts); i++ {
			prefix := strings.Join(parts[:i], ".")
			if pv, err := jsonbValueExpr(prefix); err == nil {
				badTerms = append(badTerms, "jsonb_typeof("+pv+")='array'")
			}
		}
		conds = append(conds,
			"EXISTS (SELECT 1 FROM "+quotedTable+" WHERE ("+whereSQL+") AND ("+strings.Join(badTerms, " OR ")+"))",
			"(SELECT COUNT(*) FROM (SELECT DISTINCT jsonb_typeof("+p.valExpr+") FROM "+quotedTable+" WHERE ("+whereSQL+") AND jsonb_typeof("+p.valExpr+") IN ('number','boolean','string') LIMIT 2) _t) > 1",
		)
	}
	return strings.Join(conds, " OR ")
}

func pageSQL(table string, compiled CompiledWhere, opts datastore.FindOptions) (string, error) {
	order, probes, fallbackOnly, err := orderSQL(opts.Sort, false)
	if err != nil {
		return "", err
	}
	if fallbackOnly {
		return "", nil
	}
	doc := `"_doc"`
	if len(opts.Projection) > 0 {
		keys := []string{"'_id'"}
		for _, field := range opts.Projection {
			if err := datastore.ValidateFieldPath(field); err != nil {
				return "", err
			}
			// ProjectDoc resolves nested paths after decoding the selected parent objects.
			keys = append(keys, quoteLiteral(strings.SplitN(field, ".", 2)[0]))
		}
		doc = `(SELECT COALESCE(jsonb_object_agg(key,value),'{}'::jsonb) FROM jsonb_each("_doc") WHERE key IN (` + strings.Join(keys, ",") + `))`
	}
	quotedTable := QuoteIdent(table)
	limitClause := ""
	if opts.Limit > 0 {
		limitClause += fmt.Sprintf(" LIMIT %d", opts.Limit)
	}
	if opts.Skip > 0 {
		limitClause += fmt.Sprintf(" OFFSET %d", opts.Skip)
	}

	// Unsorted or _id-only sorted queries require no homogeneity probe or windowing.
	if len(probes) == 0 {
		return "SELECT " + doc + ", FALSE FROM " + quotedTable + " WHERE " + compiled.SQL + order + limitClause, nil
	}

	probeExpr := buildSortHomogeneityProbe(quotedTable, compiled.SQL, probes)
	// Single-snapshot materialized probe + page CTE: when the homogeneity probe flags
	// mixed types, containers, or offset timestamps, PG short-circuits _page via a
	// One-Time Filter without scanning or sorting; otherwise _page executes ORDER BY ... LIMIT
	// with zero WindowAgg and streams rows in exact order via LEFT JOIN.
	return "WITH _probe AS MATERIALIZED (SELECT (" + probeExpr + ") AS fb), " +
		"_page AS MATERIALIZED (SELECT " + doc + " AS _doc FROM " + quotedTable +
		" WHERE (" + compiled.SQL + ") AND NOT (SELECT fb FROM _probe)" + order + limitClause + ") " +
		"SELECT _page._doc, _probe.fb FROM _probe LEFT JOIN _page ON TRUE", nil
}

func (c *collection) readPage(ctx context.Context, r queryRunner, table string, compiled CompiledWhere, filter datastore.Filter, opts datastore.FindOptions) ([]datastore.Document, error) {
	if compiled.Exact {
		q, err := pageSQL(table, compiled, opts)
		if err != nil {
			return nil, err
		}
		if q != "" {
			rows, err := r.Query(ctx, q, compiled.Args...)
			if err != nil {
				return nil, MapPgError(err)
			}
			defer rows.Close()
			var matches []datastore.Document
			var fallback bool
			for rows.Next() {
				var raw []byte
				if err := rows.Scan(&raw, &fallback); err != nil {
					return nil, MapPgError(err)
				}
				if fallback {
					rows.Close()
					break
				}
				if raw == nil {
					continue
				}
				doc, err := datastore.UnmarshalCanonicalJSON(raw)
				if err != nil {
					return nil, err
				}
				matches = append(matches, doc)
			}
			if err := rows.Err(); err != nil {
				return nil, MapPgError(err)
			}
			if !fallback {
				return matches, nil
			}
		}
	}
	docs, err := c.queryDocs(ctx, r, table, compiled, filter, len(opts.Sort) == 0 && opts.Skip == 0 && opts.Limit == 1)
	if err != nil {
		return nil, err
	}
	datastore.SortDocs(docs, opts.Sort)
	if opts.Skip >= int64(len(docs)) {
		return nil, nil
	}
	docs = docs[opts.Skip:]
	if opts.Limit > 0 && opts.Limit < int64(len(docs)) {
		docs = docs[:opts.Limit]
	}
	return docs, nil
}
