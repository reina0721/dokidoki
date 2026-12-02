package publication

import "context"

func (s Service) Pending(ctx context.Context) PendingReply {
	resp := PendingReply{Videos: []map[string]any{}, Message: "获取待审核视频列表失败，未获取到视频"}
	rows, err := s.Queue.PendingVideoList(ctx)
	if err != nil {
		return resp
	}
	if len(rows) == 0 {
		resp.Message = "获取待审核视频列表失败，视频数量为 0"
		return resp
	}
	resp.Success, resp.Message, resp.Videos, resp.Count = true, "获取待审核视频成功", rows, len(rows)
	return resp
}
