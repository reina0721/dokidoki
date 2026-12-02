package query

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Identity interface {
	ValidSession(context.Context, http.Subject, string) (bool, error)
}
type Accounts struct {
	Store    *store.Store
	Identity Identity
}

func (s *Accounts) CheckInvitation(ctx context.Context, code string) http.Reply {
	available := false
	reply := http.Reply{Available: &available, Message: "检查邀请码可用性失败，参数不合法"}
	if !store.Format.MatchString(code) {
		return reply
	}
	invite, err := s.Store.Invitation(ctx, code)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		reply.Message = "检查邀请码可用性失败，请求时出错！"
		return reply
	}
	available = err == nil && !invite.Disabled && invite.Assignee == nil
	reply.Success = true
	reply.Message = "邀请码检查未通过"
	if available {
		reply.Message = "邀请码检查通过"
	}
	return reply
}
