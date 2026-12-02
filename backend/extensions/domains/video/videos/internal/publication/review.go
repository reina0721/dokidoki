package publication

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"math"
)

func (s Service) Indexed() bool { return s.Index != nil && s.Index.Enabled() }
func (s Service) Review(ctx context.Context, uid int64, token string, requested float64, remove bool) Reply {
	resp := Reply{Decision: audit.Denied}
	if requested <= 0 || !s.Indexed() {
		if requested <= 0 {
			transport.ReportResult(ctx, transport.BusinessFailure)
		} else {
			resp.Decision = audit.Failed
			transport.ReportResult(ctx, transport.DependencyFailure)
		}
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
		transport.ReportResult(ctx, transport.BusinessFailure)
		resp.Message = missing
		return resp
	}
	id := int64(requested)
	attempted := false
	var generation int64
	// Direct embeddings can call Review inside a larger transaction. Only a
	// store that owns the outer commit can acknowledge its durable generation.
	bookCtx, ownsCommit := ctx, false
	if s.Intents != nil {
		if scope, ok := s.Writes.(interface {
			IndexCompletionContext(context.Context) (context.Context, bool)
		}); ok {
			bookCtx, ownsCommit = scope.IndexCompletionContext(ctx)
		}
	}
	change := Approve
	if remove {
		change = Remove
	}
	changed, err := s.Writes.ChangeIndex(ctx, id, uid, token, change, func(tx context.Context, source IndexSource, published bool) error {
		if s.Intents != nil {
			if err := s.Intents.Fence(tx, id); err != nil {
				return err
			}
			// A retry may follow a completed repair or another request. Every
			// outbound attempt needs its own independently durable generation.
			next, err := s.Intents.Intent(bookCtx, id)
			if err != nil {
				return err
			}
			generation = next
		}
		attempted = true
		return s.syncIndex(tx, id, source, published)
	})
	if err == nil {
		if s.Intents != nil && ownsCommit && generation != 0 {
			confirmed, err := s.Intents.Confirm(bookCtx, id, generation)
			if err == nil && !confirmed {
				_ = s.Intents.Recheck(bookCtx, id)
			}
		}
		transport.ReportResult(ctx, transport.Succeeded)
		resp.Success = true
		resp.Decision = audit.Unchanged
		if changed {
			resp.Decision = audit.Succeeded
		}
		if remove {
			resp.Message = "删除视频成功"
		} else {
			resp.Message = "通过待审核视频成功"
		}
		return resp
	}
	if attempted {
		s.reconcile(bookCtx, id)
	}
	resp.Decision = audit.Failed
	switch {
	case fault.Is(err, api.ErrNotFound):
		resp.Decision = audit.Denied
		transport.ReportResult(ctx, transport.BusinessFailure)
		resp.Message = missing
	case fault.Is(err, ErrArchive):
		transport.ReportResult(ctx, transport.BusinessFailure)
		resp.Message = "删除一个视频失败，保存副本失败"
	case fault.Is(err, ErrActor):
		resp.Decision = audit.Denied
		transport.ReportResult(ctx, transport.BusinessFailure)
		resp.Message = "通过一个待审核视频时出错，请求更新时出错"
		if remove {
			resp.Message = "删除一个视频失败，adminUUID 不存在"
		}
	case remove:
		transport.ReportResult(ctx, transport.Failure(err))
		resp.Message = "删除一个视频失败，删除视频失败"
	default:
		transport.ReportResult(ctx, transport.Failure(err))
		resp.Message = "通过一个待审核视频时出错，请求更新时出错"
	}
	if audit.WriteFailure(err) == audit.Unconfirmed {
		resp.Decision = audit.Unconfirmed
	}
	return resp
}
