package read

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (v Service) Home(ctx context.Context, viewer Viewer) Reply {
	rows, err := v.Store.Home(ctx, viewer.UID, viewer.BootstrapHint)
	if err != nil {
		return videoList(ctx, transport.Failure(err), "获取首页视频时出现异常", nil)
	}
	return videoList(ctx, transport.Succeeded, "获取首页视频成功", rows)
}

func (v Service) Exists(ctx context.Context, id int64) Reply {
	var exist bool
	if store, ok := v.Store.(interface {
		ExistsResult(context.Context, int64) (bool, error)
	}); ok {
		var err error
		exist, err = store.ExistsResult(ctx, id)
		transport.ReportResult(ctx, transport.Failure(err))
	} else {
		exist = v.Store.Exists(ctx, id)
	}
	reply := Reply{Success: exist, Exist: &exist, Message: "获取视频信息错误，视频不存在"}
	if exist {
		transport.ReportResult(ctx, transport.Succeeded)
		reply.Message = "视频存在"
	} else {
		transport.ReportResult(ctx, transport.BusinessFailure)
	}
	return reply
}
