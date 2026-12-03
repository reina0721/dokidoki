package http

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/query"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
)

type Reply struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	Cooling    *bool  `json:"isCoolingDown,omitempty"`
	Available  *bool  `json:"isAvailableInvitationCode,omitempty"`
	Invitation any    `json:"invitationCodeResult,omitempty"`
	User       any    `json:"userInfoResult,omitempty"`
}

func issueReply(ctx context.Context, r issue.Result) Reply {
	cooling := false
	out := Reply{Cooling: &cooling, Message: "生成邀请码失败，非法用户！"}
	switch r.State {
	case issue.Issued:
		out.Success, out.Invitation, out.Message = true, r.Invitation, "生成邀请码成功"
	case issue.OriginDenied:
		transport.ReportResult(ctx, transport.BusinessFailure)
	case issue.NewAccountCooling:
		cooling, out.Success, out.Message = true, true, "生成邀请码失败，未超出邀请码生成期限，正在冷却中（用户第一次创建邀请码）"
	case issue.Cooling:
		cooling, out.Success, out.Message = true, true, "生成邀请码失败，未超出邀请码生成期限，正在冷却中"
	case issue.RandomUnavailable, issue.CollisionsExhausted:
		out.Message = "生成邀请码失败，生成不重复的新邀请码失败"
		if r.State == issue.RandomUnavailable {
			transport.ReportResult(ctx, transport.Failure(r.Cause))
		}
	case issue.StorageUnavailable:
		out.Message = "生成邀请码失败，存储邀请码时出错"
	}
	return out
}
func availabilityReply(state query.Availability) Reply {
	available := state == query.Available
	out := Reply{Available: &available}
	switch state {
	case query.Available:
		out.Success, out.Message = true, "邀请码检查通过"
	case query.Unavailable:
		out.Success, out.Message = true, "邀请码检查未通过"
	case query.InvalidCode:
		out.Message = "检查邀请码可用性失败，参数不合法"
	default:
		out.Message = "检查邀请码可用性失败，请求时出错！"
	}
	return out
}
func listReply(r query.List) Reply {
	switch r.State {
	case query.Listed:
		return Reply{Success: true, Message: "已成功获取邀请码列表", Invitation: r.Rows}
	case query.ListDenied:
		return Reply{Message: "获取自己的邀请码失败，非法用户！", Invitation: []store.InvitationListItem{}}
	default:
		return Reply{Message: "获取自己的邀请码失败，请求时出错！", Invitation: []store.InvitationListItem{}}
	}
}
func assigneeReply(r query.Assignee) Reply {
	out := Reply{User: struct{}{}}
	switch r.State {
	case query.UserFound:
		out.Success, out.Message, out.User = true, "管理员以邀请码查询用户成功", map[string]any{"uid": r.UID, "uuid": r.UUID}
	case query.InvalidInvitation, query.Unassigned:
		out.Message = "管理员以邀请码查询用户失败，邀请码不可用"
	case query.UserNotFound:
		out.Message = "管理员以邀请码查询用户失败，未找到用户信息"
	default:
		out.Message = "管理员以邀请码查询用户失败，查询失败"
	}
	return out
}
