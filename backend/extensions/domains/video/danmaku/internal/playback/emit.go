package playback

import (
	"context"
)

func (s Service) EmitDanmaku(ctx context.Context, uuid string, in Input) Emission {
	uid, state := s.mayPost(ctx, *in.VideoID, uuid)
	if state != MayPost {
		return Emission{State: state}
	}
	if err := s.Store.InsertDanmaku(ctx, uuid, uid, in); err != nil {
		return Emission{State: InsertFailed}
	}
	return Emission{State: Sent, Input: in}
}
