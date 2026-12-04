package sqlite

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

func (s Store) Inspection() maintenance.Inspection {
	return maintenance.Inspection{ID: "invitations", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		r, err := s.DB.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var index, invalid int64
		err = r.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_index_list('invitations') WHERE name='invitations_code' AND "unique"=1 AND (SELECT count(*) FROM pragma_index_info('invitations_code') WHERE name='code')=1),count(*) FROM invitations WHERE code IS NULL`).Scan(&index, &invalid)
		if err != nil {
			return nil, err
		}
		return []maintenance.Finding{{ID: "invitations.code", Class: "sqlite.unique-index", Dimension: "code", Count: index}, {ID: "invitations.code", Class: "data.invalid-code", Dimension: "code", Count: invalid}}, nil
	}}
}
