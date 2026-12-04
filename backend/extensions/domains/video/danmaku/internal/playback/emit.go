package playback

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
)

func (s Service) EmitDanmaku(ctx context.Context, uuid string, in Input) Emission {
	uid, state := s.mayPost(ctx, *in.VideoID, uuid)
	if state != MayPost {
		return Emission{State: state}
	}
	in.Edited = clock.Now(s.Clock).UnixMilli()
	if err := s.Store.InsertDanmaku(ctx, uuid, uid, in); err != nil {
		return Emission{State: InsertFailed}
	}
	return Emission{State: Sent, Input: in}
}
