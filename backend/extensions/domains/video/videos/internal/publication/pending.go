package publication

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (s Service) Pending(ctx context.Context) PendingReply {
	resp := PendingReply{Decision: audit.Failed, Videos: []map[string]any{}, Message: "获取待审核视频列表失败，未获取到视频"}
	rows, err := s.Queue.PendingVideoList(ctx)
	if err != nil {
		transport.ReportResult(ctx, transport.Failure(err))
		return resp
	}
	resp.Decision = audit.Succeeded // an empty queue is still a confirmed read
	if len(rows) == 0 {
		transport.ReportResult(ctx, transport.BusinessFailure)
		resp.Message = "获取待审核视频列表失败，视频数量为 0"
		return resp
	}
	transport.ReportResult(ctx, transport.Succeeded)
	resp.Success, resp.Message, resp.Videos, resp.Count = true, "获取待审核视频成功", rows, len(rows)
	return resp
}
