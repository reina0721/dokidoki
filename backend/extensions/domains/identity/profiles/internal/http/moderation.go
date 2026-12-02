package httpapi

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/fields"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/review"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// For guarded mutations, decode and validate only once between path and session checks.
func (h Handlers) profileWrite(invalidSession string, prepare func(context.Context, profile.Fields) (profileRequest, string), action func(context.Context, string, profileRequest) profile.Reply) http.HandlerFunc {
	pre := func(w http.ResponseWriter, r *http.Request) (profileRequest, bool) {
		body, ok := h.body(w, r)
		if !ok {
			return profileRequest{}, false
		}
		input, msg := prepare(r.Context(), body)
		if msg != "" {
			h.write(w, profile.Reply{Message: msg})
			return input, false
		}
		return input, true
	}
	return guard(h, h.rejectSession(invalidSession), pre, func(w http.ResponseWriter, r *http.Request, subject identity.Subject, input profileRequest) {
		h.write(w, action(r.Context(), subject.UUID, input))
	})
}

func (h Handlers) moderation(r *routeList) {
	r.Post("/user/update/info", h.profileWrite("更新用户数据时失败，非法用户！", func(_ context.Context, body profile.Fields) (profileRequest, string) {
		patch, ok := fields.PrepareProfile(body, false)
		if !ok {
			return profileRequest{}, "更新用户数据时失败，参数校验未通过"
		}
		return profileRequest{fields: patch}, ""
	}, func(ctx context.Context, actor string, input profileRequest) profile.Reply {
		return h.Profile.Update(ctx, actor, input.fields)
	}))
	r.Post("/user/adminEditUserInfo", h.profileWrite("管理员编辑用户信息失败，用户校验未通过", func(ctx context.Context, body profile.Fields) (profileRequest, string) {
		n, ok := profileNumber(body["uid"])
		info, isObj := body["userInfo"].(map[string]any)
		if !ok || !isObj {
			return profileRequest{}, "管理员编辑用户信息失败，参数不合法"
		}
		patch, ok := fields.PrepareProfile(info, true)
		if !ok {
			return profileRequest{}, "管理员编辑用户信息失败，参数不合法"
		}
		uuid, out := h.Review.PrepareEdit(ctx, n, patch)
		return profileRequest{target: uuid, uid: n, fields: patch}, out.Message
	}, func(ctx context.Context, actor string, input profileRequest) profile.Reply {
		return h.Review.Edit(ctx, actor, input.target, input.uid, input.fields)
	}))
	r.Post("/user/adminClearUserInfo", h.profileWrite("管理员清空某个用户的信息失败，用户校验未通过", func(_ context.Context, body profile.Fields) (profileRequest, string) {
		uid, ok := profileNumber(body["uid"])
		if !ok || uid <= 0 {
			return profileRequest{}, "管理员清空某个用户的信息失败，参数不合法"
		}
		return profileRequest{uid: uid}, ""
	}, func(ctx context.Context, actor string, input profileRequest) profile.Reply {
		return h.Review.Clear(ctx, actor, input.uid)
	}))
	r.Post("/user/approveUserInfo", h.profileWrite("管理员通过用户信息审核失败，用户校验未通过", func(_ context.Context, body profile.Fields) (profileRequest, string) {
		uuid, _ := body["UUID"].(string)
		if uuid == "" {
			return profileRequest{}, "管理员通过用户信息审核失败，参数不合法"
		}
		return profileRequest{target: uuid}, ""
	}, func(ctx context.Context, _ string, input profileRequest) profile.Reply {
		return h.Review.Approve(ctx, input.target)
	}))
	r.Post("/user/adminRotationAllUserDataBootstrapHintController", h.simpleGuard(
		h.rejectSession("管理员重置所有用户的 userDataBootstrapHint 时失败，非法用户"), func(w http.ResponseWriter, r *http.Request, _ identity.Subject) {
			h.write(w, h.Review.Rotate(r.Context()))
		}))
	blockedDenied := profile.Reply{Message: "获取所有被封禁用户的信息失败，用户校验未通过", TotalCount: new(int64)}
	r.Get("/user/blocked/info", h.simpleGuard(h.rejectReply(blockedDenied), func(w http.ResponseWriter, r *http.Request, _ identity.Subject) {
		q, order := h.reviewQuery(r, true)
		h.write(w, h.Review.Reviews(r.Context(), q, order))
	}))
	type reviewInput struct {
		query review.Query
		order string
	}
	validatePage := func(w http.ResponseWriter, r *http.Request) (reviewInput, bool) {
		q, order := h.reviewQuery(r, false)
		if q.Page < 1 {
			h.write(w, profile.Reply{Message: "管理员获取用户信息失败，请求参数不合法", TotalCount: new(int64)})
			return reviewInput{}, false
		}
		return reviewInput{q, order}, true
	}
	reviewDenied := profile.Reply{Message: "管理员获取用户信息失败，用户校验未通过", TotalCount: new(int64)}
	r.Get("/user/adminGetUserInfo", guard(h, h.rejectReply(reviewDenied), validatePage,
		func(w http.ResponseWriter, r *http.Request, _ identity.Subject, input reviewInput) {
			h.write(w, h.Review.Reviews(r.Context(), input.query, input.order))
		}))
}
func (h Handlers) reviewQuery(r *http.Request, blocked bool) (review.Query, string) {
	q := r.URL.Query()
	page := int64(1)
	if raw := q.Get("page"); raw != "" {
		page, _ = h.Cookies.DecimalPrefix(raw)
	}
	size := h.reviewPageSize(q)
	if blocked {
		var valid bool
		size, valid = h.Cookies.DecimalPrefix(q.Get("pageSize"))
		if !valid {
			size = (1<<53 - 1)
		}
	}
	sort := q.Get("sortBy")
	if !q.Has("sortBy") {
		sort = "uid"
	}
	order := q.Get("sortOrder")
	if !q.Has("sortOrder") {
		order = "ascend"
	}
	var uid *int64
	if raw := q.Get("uid"); raw != "" {
		n, ok := h.Cookies.DecimalPrefix(raw)
		if !ok {
			n = -2
		}
		uid = &n
	}
	return review.Query{Page: page, Size: size, Sort: sort, Descending: order == "descend", PendingOnly: q.Get("isOnlyShowUserInfoUpdatedAfterReview") == "true", UID: uid, BlockedOnly: blocked}, order
}
func (h Handlers) reviewPageSize(q url.Values) int64 {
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
