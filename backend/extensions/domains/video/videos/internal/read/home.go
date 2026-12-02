package read

import (
	"context"
)

func (v Service) Home(ctx context.Context, viewer Viewer) Reply {
	rows, err := v.Store.Home(ctx, viewer.UID, viewer.BootstrapHint)
	if err != nil {
		return videoList(false, "获取首页视频时出现异常", nil)
	}
	return videoList(true, "获取首页视频成功", rows)
}

func (v Service) Exists(ctx context.Context, id int64) Reply {
	exist := v.Store.Exists(ctx, id)
	reply := Reply{Success: exist, Exist: &exist, Message: "获取视频信息错误，视频不存在"}
	if exist {
		reply.Message = "视频存在"
	}
	return reply
}
