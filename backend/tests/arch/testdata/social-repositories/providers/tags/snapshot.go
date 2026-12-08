package tags

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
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

func (s snapshotStore) Search(ctx context.Context, q api.SearchQuery) ([]api.Tag, int64, error) {
	if q.Query != "alternate" {
		return nil, 0, errors.New("unexpected tags read")
	}
	var rows []api.Tag
	err := s.Files.Read(ctx, "tags", &rows)
	return rows, 1, err
}
