package driver

import (
	"context"
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// JSONB orders numbers numerically. Text uses byte ordering, independent of database locale.
// Mixed types and composites need the contract's Go comparison, so an aggregate over the
// same snapshot tells the reader when to discard the SQL page and evaluate the full set.
func orderSQL(fields []datastore.SortField, claim bool) (order, unsupported string, err error) {
	var terms, checks []string
	for _, sf := range fields {
		dir := " ASC NULLS FIRST"
		if sf.Desc {
			dir = " DESC NULLS LAST"
		}
		if sf.Field == "_id" {
			terms = append(terms, `"_id" COLLATE "C"`+dir)
			continue
		}
		v, err := jsonbValueExpr(sf.Field)
		if err != nil {
			return "", "", err
		}
		txt, err := jsonbTextExpr(sf.Field)
		if err != nil {
			return "", "", err
		}
		if claim {
			// UTC timestamps omit a zero fraction. Strip Z to keep whole seconds before fractions.
			txt = "CASE WHEN " + txt + " LIKE '____-__-__T__:__:__%Z' THEN left(" + txt + ",-1) ELSE " + txt + " END"
		} else {
			checks = append(checks, "bit_or(CASE jsonb_typeof("+v+") WHEN 'number' THEN 1 WHEN 'boolean' THEN 2 WHEN 'string' THEN 4 WHEN 'array' THEN 8 WHEN 'object' THEN 8 ELSE 0 END) OVER () NOT IN (0,1,2,4)")
		}
		terms = append(terms, "CASE WHEN jsonb_typeof("+v+") IN ('number','boolean') THEN "+v+" END"+dir,
			"CASE WHEN jsonb_typeof("+v+")='string' THEN "+txt+` END COLLATE "C"`+dir)
	}
	if len(fields) > 0 || claim {
		terms = append(terms, `"_id" COLLATE "C" ASC`)
	}
	if len(terms) > 0 {
		order = " ORDER BY " + strings.Join(terms, ", ")
	}
	unsupported = "FALSE"
	if len(checks) > 0 {
		unsupported = strings.Join(checks, " OR ")
	}
	return order, unsupported, nil
}

func pageSQL(table string, compiled CompiledWhere, opts datastore.FindOptions) (string, error) {
	order, unsupported, err := orderSQL(opts.Sort, false)
	if err != nil {
		return "", err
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
	q := "SELECT " + doc + ", " + unsupported + " FROM " + QuoteIdent(table) + " WHERE " + compiled.SQL + order
	if opts.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", opts.Limit)
	}
	if opts.Skip > 0 {
		q += fmt.Sprintf(" OFFSET %d", opts.Skip)
	}
	return q, nil
}

func (c *collection) readPage(ctx context.Context, r queryRunner, table string, compiled CompiledWhere, filter datastore.Filter, opts datastore.FindOptions) ([]datastore.Document, error) {
	if compiled.Exact {
		q, err := pageSQL(table, compiled, opts)
		if err != nil {
			return nil, err
		}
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
