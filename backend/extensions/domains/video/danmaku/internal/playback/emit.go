package playback

import (
	"context"
)

func (s Service) EmitDanmaku(ctx context.Context, uuid string, in Input) Result {
	uid, msg := s.mayPost(ctx, *in.VideoID, uuid)
	if msg != "" {
		return Result{Message: msg}
	}
	if err := s.Store.InsertDanmaku(ctx, uuid, uid, in); err != nil {
		return Result{Message: "弹幕发送失败，存储弹幕数据失败"}
	}
	return Result{Success: true, Message: "弹幕发送成功！", Danmaku: in}
}
