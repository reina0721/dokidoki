package votes

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

type SnapshotInput struct {
	Files interface {
		Vote(context.Context, string, string) (int64, error)
	}
}

type snapshotStore struct {
	api.Store
	SnapshotInput
}

func BindSnapshot(in SnapshotInput) (result api.Store, err error) {
	return snapshotStore{SnapshotInput: in}, nil
}

func (s snapshotStore) Vote(ctx context.Context, ref, actor string, uid int64, direction string, now int64) (api.SummaryResult, error) {
	if ref != "73" || actor != "reader" || uid != 7 || direction != api.DirectionUp || now <= 0 {
		return api.SummaryResult{}, errors.New("unexpected vote")
	}
	count, err := s.Files.Vote(ctx, ref, actor)
	return api.SummaryResult{VideoUUID: "video-73", VideoID: 73, Upvotes: count, ViewerVote: direction}, err
}
