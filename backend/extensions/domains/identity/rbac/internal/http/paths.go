package endpoint

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/paths"
)

func (h Handler) paths() []route {
	return []route{
		{"POST", "/rbac/createRbacApiPath", rbacBody(h, audit.Define("rbac.path.create"), h.denied("创建 RBAC API 路径"), h.PrepareRBACCreatePath, func(ctx context.Context, actor string, in pathInput) Response {
			return decisionReply(paths.CreatePath(h.Store, ctx, actor, paths.Input(in), h.Clock, h.Bytes))
		})},
		{"DELETE", "/rbac/deleteRbacApiPath", rbacBody(h, audit.Define("rbac.path.delete"), h.reject(Response{Message: "删除 RBAC API 路径失败，用户 Token 校验未通过", IsAssigned: new(false)}), PrepareRBACDeletePath, func(ctx context.Context, actor string, in pathInput) Response {
			return decisionReply(paths.DeletePath(h.Store, ctx, actor, paths.Input(in)))
		})},
		{"GET", "/rbac/getRbacApiPath", h.read("获取 RBAC API 路径", h.list(false))},
	}
}
