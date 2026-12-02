package discussion

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (s Service) Remove(ctx context.Context, uid int64, token string, in Input, admin bool) Result {
	prefix := ""
	if admin {
		prefix = "管理员"
	}
	if !s.Validation.ValidDTO(in, "VideoID", "Route") {
		return Result{Message: prefix + "删除视频评论失败，参数不合法"}
	}
	if token == "" {
		return Result{Message: prefix + "删除视频评论失败，用户校验未通过"}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, token)
	if err != nil {
		return Result{Message: prefix + "删除视频评论失败，用户校验未通过"}
	}
	if !admin && !admission.AllowOrigin(ctx, s.Admission, admission.Guarded) {
		transport.ReportResult(ctx, transport.BusinessFailure)
		return Result{Message: "删除视频评论失败，用户校验未通过"}
	}
	err = s.Store.RemoveComment(ctx, uuid, uid, *in.VideoID, in.Route, admin)
	if errors.Is(err, ErrCommentOwner) {
		return Result{Message: "删除视频评论失败，只能删除自己的评论"}
	}
	if errors.Is(err, ErrCommentNotFound) {
		return Result{Message: prefix + "删除视频评论失败，检索视频评论结果为空或长度超过限制"}
	}
	if err != nil {
		return Result{Message: prefix + "删除视频评论时出错：无法存储记录"}
	}
	return Result{Success: true, Message: prefix + "删除视频评论成功"}
}

var ErrCommentOwner = errors.New("comment belongs to another user")
var ErrCommentNotFound = errors.New("comment not found")
