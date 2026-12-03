package httpapi

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
)

type Reply struct {
	Success           bool              `json:"success"`
	Message           string            `json:"message"`
	VideoComment      map[string]any    `json:"videoComment,omitempty"`
	VideoCommentList  *[]map[string]any `json:"videoCommentList,omitempty"`
	VideoCommentCount *int64            `json:"videoCommentCount,omitempty"`
}

func renderEmission(r discussion.Emission) Reply {
	switch r.State {
	case discussion.ActorUnavailable:
		return Reply{Message: "评论发送失败，获取发送者 UID 失败。"}
	case discussion.VideoUnavailable:
		return Reply{Message: "评论发送失败，检查视频是否被屏蔽失败"}
	case discussion.AuthorUnavailable:
		return Reply{Message: "评论发送失败，检查视频是否被屏蔽失败"}
	case discussion.RelationUnavailable:
		return Reply{Message: "评论发送失败，检查视频是否被屏蔽失败"}
	case discussion.BlockedByAuthor:
		return Reply{Message: "评论发送失败，用户被其他用户屏蔽"}
	case discussion.AuthorBlocked:
		return Reply{Message: "评论发送失败，用户已屏蔽上传者"}
	case discussion.Sent:
		return Reply{Success: true, Message: "视频评论发送成功！", VideoComment: present(r.Comment)}
	case discussion.SenderUnresolved:
		return Reply{Message: "视频评论发送成功，请尝试刷新页面"}
	default:
		return Reply{Message: "视频评论发送失败，存储视频评论数据失败"}
	}
}
func renderList(r discussion.Listing) Reply {
	if r.State == discussion.Listed {
		rows := presentPage(r.Rows)
		out := Reply{Success: true, Message: "获取视频评论列表成功，长度为零", VideoCommentList: &rows}
		if r.Count > 0 {
			out.VideoCommentCount = &r.Count
			out.Message = "获取视频评论列表成功"
		}
		return out
	}
	empty := []map[string]any{}
	zero := int64(0)
	out := Reply{Message: "获取视频评论列表失败，查询数据失败", VideoCommentList: &empty, VideoCommentCount: &zero}
	if r.State == discussion.SessionRejected {
		out.Message = "获取视频评论列表失败，用户校验未通过"
	}
	return out
}

func renderRemoval(ctx context.Context, r discussion.Removal) Reply {
	prefix := ""
	if r.AsAdmin {
		prefix = "管理员"
	}
	switch r.State {
	case discussion.RemoveInvalid:
		return Reply{Message: prefix + "删除视频评论失败，参数不合法"}
	case discussion.RemoveNoSession, discussion.RemoveUnverified:
		return Reply{Message: prefix + "删除视频评论失败，用户校验未通过"}
	case discussion.RemoveOriginRejected:
		transport.ReportResult(ctx, transport.BusinessFailure)
		return Reply{Message: "删除视频评论失败，用户校验未通过"}
	case discussion.NotOwner:
		return Reply{Message: "删除视频评论失败，只能删除自己的评论"}
	case discussion.MissingComment:
		return Reply{Message: prefix + "删除视频评论失败，检索视频评论结果为空或长度超过限制"}
	case discussion.Removed:
		return Reply{Success: true, Message: prefix + "删除视频评论成功"}
	default:
		return Reply{Message: prefix + "删除视频评论时出错：无法存储记录"}
	}
}
func renderVote(ctx context.Context, state discussion.VoteState) Reply {
	switch state {
	case discussion.VoteInvalid:
		return Reply{Message: "评论投票失败，参数异常"}
	case discussion.VoteNoSession, discussion.VoteUnverified:
		return Reply{Message: "评论投票失败，用户校验未通过"}
	case discussion.VoteOriginRejected:
		transport.ReportResult(ctx, transport.BusinessFailure)
		return Reply{Message: "评论投票失败，用户校验未通过"}
	case discussion.VoteUnchanged:
		return Reply{Message: "评论投票状态未改变"}
	case discussion.VoteChanged:
		return Reply{Success: true, Message: "评论投票更新成功"}
	default:
		return Reply{Message: "评论投票失败，请重试"}
	}
}
