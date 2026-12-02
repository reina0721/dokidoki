package query

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (s *Accounts) MyInvitations(ctx context.Context, uid int64, token string) http.Reply {
	result := http.Reply{Message: "获取自己的邀请码失败，非法用户！", Invitation: []store.InvitationListItem{}}
	ok, err := s.Identity.ValidSession(ctx, http.Subject{UID: &uid}, token)
	if err != nil || !ok {
		return result
	}
	list, err := s.Store.MyInvitations(ctx, uid)
	if err != nil {
		result.Message = "获取自己的邀请码失败，请求时出错！"
		return result
	}
	result.Success = true
	result.Message = "已成功获取邀请码列表"
	result.Invitation = list
	return result
}

func (s *Accounts) InvitationUser(ctx context.Context, code string) http.Reply {
	result := http.Reply{User: struct{}{}, Message: "管理员以邀请码查询用户失败，邀请码不可用"}
	if !store.Format.MatchString(code) {
		return result
	}
	invite, err := s.Store.Invitation(ctx, code)
	if err != nil {
		result.Message = "管理员以邀请码查询用户失败，查询失败"
		if errors.Is(err, mongo.ErrNoDocuments) {
			result.Message = "管理员以邀请码查询用户失败，未找到用户信息"
		}
		return result
	}
	if !invite.Disabled && invite.Assignee == nil {
		return result
	}
	if invite.Assignee == nil || *invite.Assignee == 0 || invite.AssigneeUUID == "" {
		result.Message = "管理员以邀请码查询用户失败，未找到用户信息"
		return result
	}
	result.Success = true
	result.Message = "管理员以邀请码查询用户成功"
	result.User = map[string]any{"uid": *invite.Assignee, "uuid": invite.AssigneeUUID}
	return result
}
