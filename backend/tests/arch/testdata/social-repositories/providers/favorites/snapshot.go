package favorites

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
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

func (s snapshotStore) ListByOwner(ctx context.Context, q api.ListQuery) ([]api.Folder, int64, error) {
	if q.OwnerAccountID != "reader" {
		return nil, 0, errors.New("unexpected favorites read")
	}
	var rows []api.Folder
	err := s.Files.Read(ctx, "favorites", &rows)
	return rows, 1, err
}
