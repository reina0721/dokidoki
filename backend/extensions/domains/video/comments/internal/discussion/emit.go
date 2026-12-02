package discussion

import (
	"context"
	"errors"
)

func (s Service) EmitComment(ctx context.Context, uuid string, in Input) Result {
	uid, msg := s.mayPost(ctx, *in.VideoID, uuid)
	if msg != "" {
		return Result{Message: msg}
	}
	row, err := s.Store.CreateComment(ctx, uuid, uid, *in.VideoID, in.Text)
	if errors.Is(err, ErrCommentSender) {
		return Result{Message: "视频评论发送成功，请尝试刷新页面"}
	}
	if err != nil {
		return Result{Message: "视频评论发送失败，存储视频评论数据失败"}
	}
	return Result{Success: true, Message: "视频评论发送成功！", VideoComment: row}
}

var ErrCommentSender = errors.New("comment sender profile unavailable")
