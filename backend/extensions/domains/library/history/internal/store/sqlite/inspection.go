package sqlite

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func Inspection(db Database) maintenance.Inspection {
	return maintenance.Inspection{ID: "history", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		r, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var out []maintenance.Finding
		for _, entry := range []struct{ id, table, idx, cols string }{{"history.watch-uuid", "watch_facts", "watch_fact_range", "owner_uuid,uid,kvid,watched_ms"}, {"history.watch-uid", "watch_facts", "watch_fact_uid", "uid"}, {"history.watch-video", "watch_facts", "watch_fact_kvid", "kvid"}, {"history.watch-time", "watch_facts", "watch_fact_time", "watched_ms"}, {"history.filter", "history_entries", "history_filter", "uid,category"}} {
			var n int64
			err = r.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list(?) WHERE name=? AND (SELECT group_concat(name,',' ORDER BY seqno) FROM pragma_index_info(?))=?`, entry.table, entry.idx, entry.idx, entry.cols).Scan(&n)
			if err != nil {
				return nil, err
			}
			out = append(out, maintenance.Finding{ID: entry.id, Class: "sqlite.index", Dimension: entry.idx, Count: n})
		}
		return out, nil
	}}
}
