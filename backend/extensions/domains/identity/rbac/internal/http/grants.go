package endpoint

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/grants"
	"net/http"
)

func (h Handler) grants() []route {
	return []route{
		{"POST", "/rbac/adminUpdateUserRole", rbacBody(h, h.denied("为用户更新角色"), PrepareRBACUserRoles, func(ctx context.Context, actor string, in userInput) Response {
			return grants.SetUserRoles(h.Store, ctx, actor, grants.Input(in))
		})},
		{"GET", "/rbac/adminGetUserRolesByUid", h.read("通过 UID 获取一个用户的角色", func(w http.ResponseWriter, r *http.Request) {
			uid, ok := h.Cookies.DecimalPrefix(r.URL.Query().Get("uid"))
			h.JSON.Encode(w, grants.UserRoles(h.Store, r.Context(), uid, ok))
		})},
	}
}
