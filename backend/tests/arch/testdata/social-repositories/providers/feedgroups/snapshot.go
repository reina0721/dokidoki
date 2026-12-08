package feedgroups

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

type SnapshotInput struct {
	Files interface {
		Read(context.Context, string, any) error
	}
}

type snapshotStore struct {
	api.Repository
	SnapshotInput
}

func BindSnapshot(in SnapshotInput) (result api.Repository, err error) {
	return snapshotStore{SnapshotInput: in}, nil
}

func (s snapshotStore) List(ctx context.Context, q api.ListQuery) ([]api.Group, int64, error) {
	if q.OwnerAccountID != "reader" {
		return nil, 0, errors.New("unexpected feedgroups read")
	}
	var rows []api.Group
	err := s.Files.Read(ctx, "feedgroups", &rows)
	return rows, 1, err
}
