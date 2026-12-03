package list

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Store interface {
	List(context.Context, string) ([]bson.M, error)
}
type Query struct{ Store Store }

type Groups struct {
	Rows []bson.M
	Err  error
}

func (s Query) List(ctx context.Context, owner string) Groups {
	rows, err := s.Store.List(ctx, owner)
	if err != nil {
		return Groups{Err: err}
	}
	return Groups{Rows: rows}
}
