package paths

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"time"
)

type Commands interface {
	CreatePath(context.Context, store.RBACPath) (store.RBACPath, error)
	DeletePath(context.Context, string) error
}

type Input struct {
	Path                     string
	Type, Color, Description *string
}

func CreatePath(s Commands, ctx context.Context, actor string, in Input) result.Reply {
	if in.Path == "" {
		return result.Reply{Message: "创建 RBAC API 路径时出错，未知错误"}
	}
	now := time.Now().UnixMilli()
	path := store.RBACPath{UUID: uuid.NewString(), Path: in.Path, Type: in.Type, Color: in.Color, Description: in.Description, Created: now, Edited: now, Creator: actor, Editor: actor}
	created, err := s.CreatePath(ctx, path)
	if err != nil {
		return result.Reply{Message: "创建 RBAC API 路径失败，数据插入失败"}
	}
	assigned := false
	created.IsAssignedOnce = &assigned
	return result.Reply{Success: true, Message: "创建 RBAC API 路径成功", Result: created}
}

func DeletePath(s Commands, ctx context.Context, _ string, in Input) result.Reply {
	assigned := false
	resp := result.Reply{IsAssigned: &assigned}
	err := s.DeletePath(ctx, in.Path)
	switch {
	case errors.Is(err, store.ErrRBACAssigned):
		assigned = true
		resp.Message = "删除 RBAC API 路径失败，该 API 路径已经被绑定到一个角色，请先将其从角色中移出才能删除。"
	case err != nil:
		resp.Message = "删除 RBAC API 路径失败，数据删除失败"
	default:
		resp.Success, resp.Message = true, "删除 RBAC API 路径成功"
	}
	return resp
}
