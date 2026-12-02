package roles

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"time"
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

func CreateRole(s Commands, ctx context.Context, actor string, in Input) result.Reply {
	if in.Name == "" {
		return result.Reply{Message: "创建 RBAC 角色时出错，未知错误"}
	}
	now, version := time.Now().UnixMilli(), 0
	role := store.RBACRole{UUID: uuid.NewString(), Name: in.Name, Type: in.Type, Color: in.Color, Description: in.Description, Permissions: []string{}, Version: &version, Created: now, Edited: now, Creator: actor, Editor: actor}
	created, err := s.CreateRole(ctx, role)
	if err != nil {
		return result.Reply{Message: "创建 RBAC 角色失败，数据插入失败"}
	}
	return result.Reply{Success: true, Message: "创建 RBAC 角色成功", Result: created}
}

func DeleteRole(s Commands, ctx context.Context, _ string, in Input) result.Reply {
	if err := s.DeleteRole(ctx, in.Name); err != nil {
		return result.Reply{Message: "删除 RBAC 角色失败，数据插入失败"}
	}
	return result.Reply{Success: true, Message: "删除 RBAC 角色成功"}
}

func SetPermissions(s Commands, ctx context.Context, actor string, in Input) result.Reply {
	role, err := s.SetPermissions(ctx, in.Name, actor, in.Permissions, time.Now().UnixMilli())
	if errors.Is(err, store.ErrRBACReference) {
		return result.Reply{Message: "为角色更新 API 路径权限失败，检查 API 路径未通过，可能是因为将一个不存在的路径添加到角色中"}
	}
	if err != nil {
		return result.Reply{Message: "为角色更新 API 路径权限失败，更新失败"}
	}
	return result.Reply{Success: true, Message: "为角色更新 API 路径权限成功", Result: role}
}
