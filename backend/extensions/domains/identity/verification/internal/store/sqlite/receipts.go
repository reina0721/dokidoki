package sqlite

import (
	"context"
	"encoding/hex"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type Ledger struct{ DB Database }

func validID(id string) bool {
	if len(id) != 24 || id == "000000000000000000000000" || id != strings.ToLower(id) {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
func (r *Repository) Prepare(ctx context.Context) error {
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return err
	}
	var n int
	err = run.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list('verification_delivery_receipts') i WHERE i.name='verification_receipt_review' AND i.partial=0 AND (SELECT group_concat(name,',' ORDER BY seqno) FROM pragma_index_info(i.name))='open,reserved_at,id'`).Scan(&n)
	if err == nil && n != 1 {
		return invalid
	}
	return err
}
func (l Ledger) record(ctx context.Context, id, outcome, restoration string, open bool) error {
	run, err := l.DB.Runner(ctx)
	if err != nil {
		return err
	}
	res, err := run.ExecContext(ctx, `UPDATE verification_delivery_receipts SET outcome=?,restoration=?,open=?,revision=revision+1,recorded_at=cast(unixepoch('subsec')*1000 AS INTEGER)
 WHERE id=? AND (outcome='reserved' OR (outcome=? AND restoration='failed' AND ? IN('restored','superseded')))`, outcome, restoration, open, id, outcome, restoration)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 1 {
		return err
	}
	var matches bool
	err = run.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM verification_delivery_receipts WHERE id=? AND outcome=? AND restoration=?)", id, outcome, restoration).Scan(&matches)
	if err == nil && !matches {
		return conflict
	}
	return err
}
func (l Ledger) Pending(ctx context.Context, before time.Time, after string) ([]api.Receipt, error) {
	if before.IsZero() || after != "" && !validID(after) {
		return nil, invalid
	}
	run, err := l.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	query := "SELECT id,kind,outcome,restoration,reserved_at,revision FROM verification_delivery_receipts WHERE open=1 AND reserved_at<=?"
	args := []any{before.UnixMilli()}
	if after != "" {
		var at int64
		err = run.QueryRowContext(ctx, "SELECT reserved_at FROM verification_delivery_receipts WHERE id=? AND reserved_at<=?", after, before.UnixMilli()).Scan(&at)
		if err != nil {
			return nil, err
		}
		query += " AND (reserved_at,id)>(?,?)"
		args = append(args, at, after)
	}
	rows, err := run.QueryContext(ctx, query+" ORDER BY reserved_at,id LIMIT 33", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]api.Receipt, 0, 33)
	for rows.Next() {
		var item api.Receipt
		var millis int64
		if err := rows.Scan(&item.ID, &item.Kind, &item.Outcome, &item.Restoration, &millis, &item.Revision); err != nil {
			return nil, err
		}
		item.ReservedAt = time.UnixMilli(millis).UTC()
		if !validID(item.ID) || item.ReservedAt.IsZero() {
			return nil, invalid
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (l Ledger) Acknowledge(ctx context.Context, id string, before time.Time, revision int64) (bool, error) {
	if !validID(id) || before.IsZero() || revision < 1 {
		return false, invalid
	}
	run, err := l.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	res, err := run.ExecContext(ctx, "UPDATE verification_delivery_receipts SET open=0,reviewed_revision=?,reviewed_at=cast(unixepoch('subsec')*1000 AS INTEGER),revision=revision+1 WHERE id=? AND open=1 AND revision=? AND reserved_at<=?", revision, id, revision, before.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
