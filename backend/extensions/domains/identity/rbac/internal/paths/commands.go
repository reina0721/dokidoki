package paths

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
)

type Commands interface {
	CreatePath(context.Context, store.RBACPath) (store.RBACPath, error)
	DeletePath(context.Context, string) error
}

type Input struct {
	Path                     string
	Type, Color, Description *string
}

func CreatePath(s Commands, ctx context.Context, actor string, in Input, wall clock.Source, bytes io.Reader) result.Reply {
	if in.Path == "" {
		return result.Reply{Disposition: audit.Denied, Message: "创建 RBAC API 路径时出错，未知错误"}
	}
	now := clock.Now(wall).UnixMilli()
	id, err := uuid.NewRandomFromReader(entropy.Reader(bytes))
	if err != nil {
		return result.Reply{Disposition: audit.Failed, Message: "创建 RBAC API 路径失败，数据插入失败"}
	}
	path := store.RBACPath{UUID: id.String(), Path: in.Path, Type: in.Type, Color: in.Color, Description: in.Description, Created: now, Edited: now, Creator: actor, Editor: actor}
	created, err := s.CreatePath(ctx, path)
	if err != nil {
		return result.Reply{Disposition: audit.WriteFailure(err), Message: "创建 RBAC API 路径失败，数据插入失败"}
	}
	assigned := false
	created.IsAssignedOnce = &assigned
	return result.Reply{Disposition: audit.Succeeded, Success: true, Message: "创建 RBAC API 路径成功", Result: created}
}

func DeletePath(s Commands, ctx context.Context, _ string, in Input) result.Reply {
	assigned := false
	resp := result.Reply{IsAssigned: &assigned}
	var err error
	resp.Disposition = audit.Unconfirmed
	if repository, ok := s.(interface {
		DeletePathMatched(context.Context, string) (bool, error)
	}); ok {
		var matched bool
		matched, err = repository.DeletePathMatched(ctx, in.Path)
		resp.Disposition = audit.Unchanged
		if matched {
			resp.Disposition = audit.Succeeded
		}
	} else {
		err = s.DeletePath(ctx, in.Path)
	}
	switch {
	case fault.Is(err, store.ErrRBACAssigned):
		resp.Disposition = audit.Denied
		assigned = true
		resp.Message = "删除 RBAC API 路径失败，该 API 路径已经被绑定到一个角色，请先将其从角色中移出才能删除。"
	case err != nil:
		resp.Disposition = audit.WriteFailure(err)
		resp.Message = "删除 RBAC API 路径失败，数据删除失败"
	default:
		resp.Success, resp.Message = true, "删除 RBAC API 路径成功"
	}
	return resp
}
