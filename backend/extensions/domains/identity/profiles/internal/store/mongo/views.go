package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type Composite struct {
	profile.PrivateViews
	Records *Profiles
}

func (p Composite) ReviewPage(ctx context.Context, q api.ReviewQuery) ([]api.Row, int64, error) {
	var rows []profile.Fields
	var count int64
	err := p.Records.Tx.Within(ctx, func(tx context.Context) error { var err error; rows, count, err = p.Records.Reviews(tx, q); return err })
	if rows == nil || err != nil {
		return nil, count, err
	}
	out := make([]api.Row, len(rows))
	for i, row := range rows {
		out[i] = profile.ProjectRow(row)
	}
	return out, count, nil
}
