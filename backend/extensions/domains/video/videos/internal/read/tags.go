package read

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (v Service) Tags(ctx context.Context, ids []float64) Reply {
	if len(ids) == 0 {
		return videoList(ctx, transport.BusinessFailure, "无法通过 TAG ID 获取视频，请求参数不合法", nil)
	}
	rows, err := v.Store.ByTags(ctx, ids)
	if err != nil {
		return videoList(ctx, transport.Failure(err), "通过 TAG ID 搜索时出错，搜索视频出错", nil)
	}
	if len(rows) == 0 {
		return videoList(ctx, transport.Succeeded, "通过 TAG ID 搜索未找到视频", rows)
	}
	return videoList(ctx, transport.Succeeded, "通过 TAG ID 搜索视频成功", rows)
}
