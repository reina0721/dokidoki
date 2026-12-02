package playback

import (
	"context"
)

func (s Service) Danmaku(ctx context.Context, id int64, uid int64, hint string) Result {
	rows, err := s.Read.Danmaku(ctx, id, uid, hint)
	if err != nil {
		return Result{Message: "获取弹幕列表失败，查询失败"}
	}
	msg := "弹幕列表为空"
	if len(rows) > 0 {
		msg = "获取弹幕列表成功"
	}
	return Result{Success: true, Message: msg, Danmaku: rows}
}
