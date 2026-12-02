package endpoint

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/roles"
)

func (h Handler) roles() []route {
	return []route{
		{"POST", "/rbac/createRbacRole", rbacBody(h, h.denied("创建 RBAC 角色"), h.PrepareRBACCreateRole, func(ctx context.Context, actor string, in roleInput) Response {
			return roles.CreateRole(h.Store, ctx, actor, roles.Input(in))
		})},
		{"DELETE", "/rbac/deleteRbacRole", rbacBody(h, h.denied("删除 RBAC 角色"), PrepareRBACDeleteRole, func(ctx context.Context, actor string, in roleInput) Response {
			return roles.DeleteRole(h.Store, ctx, actor, roles.Input(in))
		})},
		{"POST", "/rbac/updateApiPathPermissionsForRole", rbacBody(h, h.denied("为角色更新 API 路径权限"), PrepareRBACPermissions, func(ctx context.Context, actor string, in roleInput) Response {
			return roles.SetPermissions(h.Store, ctx, actor, roles.Input(in))
		})},
		{"GET", "/rbac/getRbacRole", h.read("获取 RBAC 角色", h.list(true))},
	}
}
