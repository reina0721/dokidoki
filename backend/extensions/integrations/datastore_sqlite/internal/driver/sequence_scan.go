package driver

import (
	"context"
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

var _ datastore.SequenceScanner = (*sqliteBackend)(nil)

// ScanSequences releases each page before invoking callbacks, including on single-connection stores.
func (b *sqliteBackend) ScanSequences(ctx context.Context, owner string, fn func(string, int64) error) error {
	if fn == nil || strings.TrimSpace(owner) == "" {
		return fmt.Errorf("%w: sequence owner and callback required", datastore.ErrInvalidQuery)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	const pageSize = 128
	type item struct {
		key   string
		value int64
	}
	var after string
	const stmt = `SELECT seq_key,val FROM _dokidoki_sequences WHERE owner=? AND seq_key>? ORDER BY seq_key LIMIT ?`
	for {
		page := make([]item, 0, pageSize)
		err := b.withReadConn(ctx, owner, func(q sqlExecQuerier, _ *sqliteTx) error {
			rows, err := q.QueryContext(ctx, stmt, owner, after, pageSize)
			if err != nil {
				return mapSQLiteErr(err)
			}
			defer rows.Close()
			for rows.Next() {
				var rec item
				if err := rows.Scan(&rec.key, &rec.value); err != nil {
					return mapSQLiteErr(err)
				}
				page = append(page, rec)
			}
			return mapSQLiteErr(rows.Err())
		})
		if err != nil {
			return err
		}
		for _, rec := range page {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := fn(rec.key, rec.value); err != nil {
				return err
			}
			after = rec.key
		}
		if len(page) < pageSize {
			return nil
		}
	}
}
