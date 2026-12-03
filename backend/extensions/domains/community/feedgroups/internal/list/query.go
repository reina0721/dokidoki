package list

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

type Store interface {
	Groups(context.Context, string) ([]api.Group, error)
}
type Query struct{ Store Store }

type Groups struct {
	Rows []api.Group
	Err  error
}

func (s Query) List(ctx context.Context, owner string) Groups {
	rows, err := s.Store.Groups(ctx, owner)
	if err != nil {
		return Groups{Err: err}
	}
	return Groups{Rows: rows}
}
