package driver

import (
	"context"
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

var _ datastore.SequenceScanner = (*Backend)(nil)

// ScanSequences releases each page before invoking callbacks, including on single-connection stores.
func (b *Backend) ScanSequences(ctx context.Context, owner string, fn func(string, int64) error) error {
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
	r, _, err := b.runner(ctx, owner)
	if err != nil {
		return err
	}
	const q = `SELECT seq_key,val FROM "` + metaSequencesTable + `" WHERE owner=$1 AND seq_key>$2 ORDER BY seq_key LIMIT $3`
	for {
		rows, err := r.Query(ctx, q, owner, after, pageSize)
		if err != nil {
			return MapPgError(err)
		}
		page := make([]item, 0, pageSize)
		for rows.Next() {
			var rec item
			if err := rows.Scan(&rec.key, &rec.value); err != nil {
				rows.Close()
				return MapPgError(err)
			}
			page = append(page, rec)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return MapPgError(err)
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
