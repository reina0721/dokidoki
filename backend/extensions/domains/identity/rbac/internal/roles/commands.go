package roles

import (
	"context"
	"io"

	"github.com/google/uuid"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Commands interface {
	CreateRole(context.Context, store.RBACRole) (store.RBACRole, error)
	DeleteRole(context.Context, string) error
	SetPermissions(context.Context, string, string, []string, int64) (store.RBACRole, error)
}

type Input struct {
	Name                     string
	Type, Color, Description *string
	Permissions              []string
}

func CreateRole(s Commands, ctx context.Context, actor string, in Input, wall clock.Source, bytes io.Reader) result.Reply {
	if in.Name == "" {
		return result.Reply{Disposition: audit.Denied, Message: "创建 RBAC 角色时出错，未知错误"}
	}
	now, version := clock.Now(wall).UnixMilli(), 0
	id, err := uuid.NewRandomFromReader(entropy.Reader(bytes))
	if err != nil {
		return result.Reply{Disposition: audit.Failed, Message: "创建 RBAC 角色失败，数据插入失败"}
	}
	role := store.RBACRole{UUID: id.String(), Name: in.Name, Type: in.Type, Color: in.Color, Description: in.Description, Permissions: []string{}, Version: &version, Created: now, Edited: now, Creator: actor, Editor: actor}
	created, err := s.CreateRole(ctx, role)
	if err != nil {
		return result.Reply{Disposition: audit.WriteFailure(err), Message: "创建 RBAC 角色失败，数据插入失败"}
	}
	return result.Reply{Disposition: audit.Succeeded, Success: true, Message: "创建 RBAC 角色成功", Result: created}
}

func DeleteRole(s Commands, ctx context.Context, _ string, in Input) result.Reply {
	outcome := audit.Unconfirmed
	var err error
	if repository, ok := s.(interface {
		DeleteRoleMatched(context.Context, string) (bool, error)
	}); ok {
		var matched bool
		matched, err = repository.DeleteRoleMatched(ctx, in.Name)
		outcome = audit.Unchanged
		if matched {
			outcome = audit.Succeeded
		}
	} else {
		err = s.DeleteRole(ctx, in.Name)
	}
	if err != nil {
		return result.Reply{Disposition: audit.WriteFailure(err), Message: "删除 RBAC 角色失败，数据插入失败"}
	}
	return result.Reply{Disposition: outcome, Success: true, Message: "删除 RBAC 角色成功"}
}

func SetPermissions(s Commands, ctx context.Context, actor string, in Input, wall clock.Source) result.Reply {
	role, err := s.SetPermissions(ctx, in.Name, actor, in.Permissions, clock.Now(wall).UnixMilli())
	if fault.Is(err, store.ErrRBACReference) {
		return result.Reply{Disposition: audit.Denied, Message: "为角色更新 API 路径权限失败，检查 API 路径未通过，可能是因为将一个不存在的路径添加到角色中"}
	}
	if err != nil {
		outcome := audit.WriteFailure(err)
		if fault.Is(err, mongo.ErrNoDocuments) {
			outcome = audit.Denied
		}
		return result.Reply{Disposition: outcome, Message: "为角色更新 API 路径权限失败，更新失败"}
	}
	return result.Reply{Disposition: audit.Succeeded, Success: true, Message: "为角色更新 API 路径权限成功", Result: role}
}
