package sqlite

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func Inspection(db Database) maintenance.Inspection {
	return maintenance.Inspection{ID: "favorites", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		r, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var rows []maintenance.Finding
		for _, index := range []struct {
			id, column string
			unique     bool
		}{{"favorites.id", "favorites_id", true}, {"favorites.owner", "creator", false}} {
			var present int64
			err = r.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list('favorites') i
				WHERE i."unique"=? AND i.partial=0
				AND (SELECT group_concat(name,',' ORDER BY seqno) FROM pragma_index_info(i.name))=?`, index.unique, index.column).Scan(&present)
			if err != nil {
				return nil, err
			}
			rows = append(rows, maintenance.Finding{ID: index.id, Class: "sqlite.index", Dimension: index.column, Count: present})
		}
		return rows, nil
	}}
}
