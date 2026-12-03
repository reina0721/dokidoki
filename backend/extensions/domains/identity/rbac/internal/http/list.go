package endpoint

import (
	"context"
	"github.com/ggicci/httpin/core"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"maps"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (h Handler) pageSize(q url.Values) int64 {
	if !q.Has("pageSize") {
		return 100
	}
	raw := strings.TrimSpace(q.Get("pageSize"))
	if raw == "" {
		return 1
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		if i, ok := h.Cookies.DecimalPrefix(raw); ok {
			return min(100, max(1, i))
		}
		return 100
	}
	return int64(min(100, max(1, n)))
}
func (h Handler) list(roles bool) http.HandlerFunc {
	var prototype any = pathInput{}
	if roles {
		prototype = roleInput{}
	}
	binder, err := core.New(prototype)
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := h.Cookies.DecimalPrefix(q.Get("page"))
		search := store.RBACSearch{Page: page, PageSize: h.pageSize(q)}
		// Bind only the URL query. A GET body must never supply search fields.
		maps.DeleteFunc(q, func(_ string, v []string) bool { return len(v) == 0 || v[0] == "" })
		var path pathInput
		var role roleInput
		var target any = &path
		if roles {
			target = &role
		}
		if err := binder.DecodeTo(&http.Request{Form: q, PostForm: q}, target); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		search.Path.Path, search.Path.Type, search.Path.Color, search.Path.Description = path.Path, path.Type, path.Color, path.Description
		search.Role.Name, search.Role.Type, search.Role.Color, search.Role.Description = role.Name, role.Type, role.Color, role.Description
		h.JSON.Encode(w, h.listResult(r.Context(), search, roles))
	}
}
func (s Handler) listResult(ctx context.Context, q store.RBACSearch, roles bool) Response {
	if roles {
		return pageReply(result.Search(ctx, q, s.Store.ListRoles), "RBAC 角色", projectRole)
	}
	return pageReply(result.Search(ctx, q, s.Store.ListPaths), "RBAC API 路径", projectPath)
}
func pageReply[T, U any](page result.Page[T], kind string, project func(T) U) Response {
	if page.State != result.Found {
		return Response{Message: "获取 " + kind + " 失败，获取数据失败"}
	}
	return Response{Success: true, Message: "查询 RBAC API 路径成功", Count: &page.Count, Result: projectRows(page.Rows, project)}
}
