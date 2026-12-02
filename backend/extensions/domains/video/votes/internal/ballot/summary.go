package ballot

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

type Viewer interface {
	ViewerUID(context.Context, string) (int64, error)
}

type Counts interface {
	Direction(ctx context.Context, videoID, uid int64, down bool) (count int64, mine bool, err error)
}

type Summary struct {
	Accounts Viewer
	Counts   Counts
}

func (s Summary) Votes(ctx context.Context, videoID int64, uuid string) (api.Summary, error) {
	var out api.Summary
	var uid int64
	if uuid != "" {
		value, err := s.Accounts.ViewerUID(ctx, uuid)
		if err != nil {
			return out, err
		}
		uid = value
	}
	var up, down error
	out.Upvotes, out.Upvoted, up = s.Counts.Direction(ctx, videoID, uid, false)
	out.Downvotes, out.Downvoted, down = s.Counts.Direction(ctx, videoID, uid, true)
	return out, errors.Join(up, down)
}
