package discussion

import (
	"context"
)

func (s Service) Comments(ctx context.Context, id, page, size int64, uuid, token string) Result {
	empty := []map[string]any{}
	zero := int64(0)
	out := Result{VideoCommentCount: &zero, VideoCommentList: &empty}
	if uuid != "" && token != "" {
		ok, err := s.Accounts.ValidSession(ctx, Subject{UUID: uuid}, token)
		if !ok || err != nil {
			out.Message = "获取视频评论列表失败，用户校验未通过"
			return out
		}
	} else {
		uuid = ""
		token = ""
	}
	rows, count, err := s.Read.Comments(ctx, id, page, size, uuid, token)
	if err != nil {
		out.Message = "获取视频评论列表失败，查询数据失败"
		return out
	}
	out.Success = true
	out.VideoCommentCount = nil
	out.VideoCommentList = &rows
	out.Message = "获取视频评论列表成功，长度为零"
	if count > 0 {
		out.VideoCommentCount = &count
		out.Message = "获取视频评论列表成功"
	}
	return out
}
