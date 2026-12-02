package read

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (v Service) Search(ctx context.Context, keyword string) Reply {
	if keyword == "" {
		return videoList(ctx, transport.BusinessFailure, "使用关键字搜索视频失败，必要参数为空", nil)
	}
	if v.SearchIndex == nil || !v.SearchIndex.Enabled() {
		return videoList(ctx, transport.DependencyFailure, "使用关键字搜索视频失败，必要参数为空", nil)
	}
	ids, err := v.SearchIndex.Search(ctx, keyword)
	if err != nil {
		return videoList(ctx, transport.Failure(err), "使用关键字搜索视频失败，搜索失败", nil)
	}
	if len(ids) == 0 {
		return videoList(ctx, transport.Succeeded, "使用关键字搜索视频成功，但搜索结果为空", nil)
	}
	rows, err := v.Store.ByKeywords(ctx, ids)
	if err != nil {
		return videoList(ctx, transport.Failure(err), "使用关键字搜索视频失败，搜索到视频了，但是视频数据获取异常", nil)
	}
	if len(rows) == 0 {
		return videoList(ctx, transport.Succeeded, "使用关键字搜索视频成功，但没有已公开的视频", nil)
	}
	return videoList(ctx, transport.Succeeded, "使用关键字搜索视频成功", rows)
}
