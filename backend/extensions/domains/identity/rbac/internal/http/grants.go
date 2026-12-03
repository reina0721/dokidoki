package endpoint

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/grants"
)

func (h Handler) grants() []route {
	return []route{
		{"POST", "/rbac/adminUpdateUserRole", rbacBody(h, audit.Define("rbac.user.roles"), h.denied("为用户更新角色"), PrepareRBACUserRoles, func(ctx context.Context, actor string, in userInput) Response {
			return decisionReply(grants.SetUserRoles(h.Store, ctx, actor, grants.Input(in), h.Clock))
		})},
		{"GET", "/rbac/adminGetUserRolesByUid", h.read("通过 UID 获取一个用户的角色", func(w http.ResponseWriter, r *http.Request) {
			uid, ok := h.Cookies.DecimalPrefix(r.URL.Query().Get("uid"))
			h.JSON.Encode(w, decisionReply(grants.UserRoles(h.Store, r.Context(), uid, ok)))
		})},
	}
}
