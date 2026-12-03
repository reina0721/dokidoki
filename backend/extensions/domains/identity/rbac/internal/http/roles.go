package endpoint

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/roles"
)

func (h Handler) roles() []route {
	return []route{
		{"POST", "/rbac/createRbacRole", rbacBody(h, audit.Define("rbac.role.create"), h.denied("创建 RBAC 角色"), h.PrepareRBACCreateRole, func(ctx context.Context, actor string, in roleInput) Response {
			return decisionReply(roles.CreateRole(h.Store, ctx, actor, roles.Input(in), h.Clock, h.Bytes))
		})},
		{"DELETE", "/rbac/deleteRbacRole", rbacBody(h, audit.Define("rbac.role.delete"), h.denied("删除 RBAC 角色"), PrepareRBACDeleteRole, func(ctx context.Context, actor string, in roleInput) Response {
			return decisionReply(roles.DeleteRole(h.Store, ctx, actor, roles.Input(in)))
		})},
		{"POST", "/rbac/updateApiPathPermissionsForRole", rbacBody(h, audit.Define("rbac.role.permissions"), h.denied("为角色更新 API 路径权限"), PrepareRBACPermissions, func(ctx context.Context, actor string, in roleInput) Response {
			return decisionReply(roles.SetPermissions(h.Store, ctx, actor, roles.Input(in), h.Clock))
		})},
		{"GET", "/rbac/getRbacRole", h.read("获取 RBAC 角色", h.list(true))},
	}
}
