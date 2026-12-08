package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		SequencePrefixes: []string{"user"},
		ID:               "accounts",
		Order:            20,
		Suborder:         0,
		Collections:      collections(),
		Seed: func(ctx context.Context, st datastore.Store) error {
			var last struct {
				UID int64 `store:"uid"`
			}
			err := st.Collection("user-auths").FindOne(ctx, datastore.Gt("uid", int64(0)), datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("uid")}, Projection: []string{"uid"}}, &last)
			if errors.Is(err, datastore.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			_, err = st.EnsureSequenceAtLeast(ctx, "user", last.UID)
			return err
		},
	}
}
