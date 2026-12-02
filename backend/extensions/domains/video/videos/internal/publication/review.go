package publication

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"math"
)

func (s Service) Indexed() bool { return s.Index != nil && s.Index.Enabled() }
func (s Service) Review(ctx context.Context, uid int64, token string, requested float64, remove bool) Reply {
	resp := Reply{}
	if requested <= 0 || s.Index == nil || !s.Index.Enabled() {
		if remove {
			resp.Message = "删除一个视频失败，参数不合法"
		} else if requested <= 0 {
			resp.Message = "通过一个待审核视频失败，参数校验失败"
		} else {
			resp.Message = "通过待审核视频失败，搜索服务不可用，请重试"
		}
		return resp
	}

	missing := "通过待审核视频失败，视频不存在"
	if remove {
		missing = "删除一个视频失败，查询视频数据失败"
	}
	if math.Trunc(requested) != requested || requested > float64(1<<53-1) {
		resp.Message = missing
		return resp
	}
	id := int64(requested)
	attempted := false
	change := Approve
	if remove {
		change = Remove
	}
	err := s.Writes.ChangeIndex(ctx, id, uid, token, change, func(tx context.Context, source IndexSource, published bool) error {
		attempted = true
		return s.syncIndex(tx, id, source, published)
	})
	if err == nil {
		resp.Success = true
		if remove {
			resp.Message = "删除视频成功"
		} else {
			resp.Message = "通过待审核视频成功"
		}
		return resp
	}
	if attempted {
		s.reconcile(ctx, id)
	}
	switch {
	case errors.Is(err, api.ErrNotFound):
		resp.Message = missing
	case errors.Is(err, ErrArchive):
		resp.Message = "删除一个视频失败，保存副本失败"
	case errors.Is(err, ErrActor) && remove:
		resp.Message = "删除一个视频失败，adminUUID 不存在"
	case remove:
		resp.Message = "删除一个视频失败，删除视频失败"
	default:
		resp.Message = "通过一个待审核视频时出错，请求更新时出错"
	}
	return resp
}
