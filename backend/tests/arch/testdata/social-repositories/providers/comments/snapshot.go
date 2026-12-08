package comments

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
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

func (s snapshotStore) List(ctx context.Context, q api.ListQuery) ([]api.Comment, int64, error) {
	if q.ViewerAccountID != "" || q.VideoRef != "71" || q.Page != 2 || q.PageSize != 3 {
		return nil, 0, errors.New("unexpected comments read")
	}
	var rows []api.Comment
	err := s.Files.Read(ctx, "comments", &rows)
	return rows, 8, err
}
