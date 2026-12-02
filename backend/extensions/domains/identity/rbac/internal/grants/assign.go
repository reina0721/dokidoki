package grants

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"time"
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

func SetUserRoles(s Commands, ctx context.Context, _ string, in Input) result.Reply {
	if in.UUID == "" && (in.UID == nil || *in.UID == 0) {
		return result.Reply{Message: "管理员更新用户角色失败，未找到用户 UUID"}
	}
	err := s.SetUserRoles(ctx, store.Subject{UUID: in.UUID, UID: in.UID}, in.Roles, time.Now().UnixMilli())
	if errors.Is(err, store.ErrRBACReference) {
		return result.Reply{Message: "管理员更新用户角色失败，检查角色未通过，可能是因为将一个不存在的角色绑定给用户"}
	}
	if err != nil {
		return result.Reply{Message: "管理员更新用户角色失败，更新失败"}
	}
	return result.Reply{Success: true, Message: "管理员更新用户角色成功"}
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
