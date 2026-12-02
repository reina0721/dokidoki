package grants

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Commands interface {
	SetUserRoles(context.Context, store.Subject, []string, int64) error
	UserRoles(context.Context, int64) (store.RBACUserRoles, error)
}

type Input struct {
	UUID  string
	UID   *int64
	Roles []string
}

func SetUserRoles(s Commands, ctx context.Context, actor string, in Input, wall clock.Source) result.Reply {
	if in.UUID == "" && (in.UID == nil || *in.UID == 0) {
		return result.Reply{Disposition: audit.Denied, Message: "管理员更新用户角色失败，未找到用户 UUID"}
	}
	err := s.SetUserRoles(ctx, store.Subject{UUID: in.UUID, UID: in.UID}, in.Roles, clock.Now(wall).UnixMilli())
	if fault.Is(err, store.ErrRBACReference) {
		return result.Reply{Disposition: audit.Denied, Message: "管理员更新用户角色失败，检查角色未通过，可能是因为将一个不存在的角色绑定给用户"}
	}
	if err != nil {
		outcome := audit.WriteFailure(err)
		if fault.Is(err, mongo.ErrNoDocuments) {
			outcome = audit.Denied
		}
		return result.Reply{Disposition: outcome, Message: "管理员更新用户角色失败，更新失败"}
	}
	return result.Reply{Disposition: audit.Succeeded, Success: true, Message: "管理员更新用户角色成功"}
}

func UserRoles(s Commands, ctx context.Context, uid int64, valid bool) result.Reply {
	if !valid {
		return result.Reply{Message: "通过 UID 获取一个用户的角色失败，查询数据失败"}
	}
	user, err := s.UserRoles(ctx, uid)
	if err != nil {
		return result.Reply{Message: "通过 UID 获取一个用户的角色失败，查询数据失败"}
	}
	return result.Reply{Success: true, Message: "通过 UID 获取一个用户的角色成功", Result: user}
}
