package danmaku

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

type SnapshotInput struct {
	Files interface {
		Read(context.Context, string, any) error
	}
}

type snapshotStore struct {
	api.Store
	SnapshotInput
}

func BindSnapshot(in SnapshotInput) (result api.Store, err error) {
	return snapshotStore{SnapshotInput: in}, nil
}

func (s snapshotStore) List(ctx context.Context, q api.RangeQuery) ([]api.Item, error) {
	if q.ViewerAccountID != "reader" || q.VideoRef != "72" {
		return nil, errors.New("unexpected danmaku read")
	}
	var rows []api.Item
	err := s.Files.Read(ctx, "danmaku", &rows)
	return rows, err
}
