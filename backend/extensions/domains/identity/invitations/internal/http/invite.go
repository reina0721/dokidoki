package http

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/query"
	"net/http"
)

type Subject = query.Subject
type Cookies = struct{ UID, UUID, Token, Email, BootstrapHint string }
type CookieReader interface {
	Read(*http.Request) Cookies
	DecimalPrefix(string) (int64, bool)
}
type Decisions interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
}
type JSON interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Write(http.ResponseWriter, any)
}
type Issues interface {
	CreateInvitation(context.Context, int64, string) issue.Result
}
type Queries interface {
	CheckInvitation(context.Context, string) (query.Availability, error)
	MyInvitations(context.Context, int64, string) query.List
	InvitationUser(context.Context, string) query.Assignee
}

func Register(routes transport.Routes, issue Issues, query Queries, guard Decisions, cookies CookieReader, web JSON) error {
	withUID := func(action func(context.Context, int64, string) Reply) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c := cookies.Read(r)
			uid, ok := cookies.DecimalPrefix(c.UID)
			if !ok {
				uid = -1
			}
			web.Write(w, action(r.Context(), uid, c.Token))
		}
	}
	check := func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Code string `json:"invitationCode"`
		}
		if web.Read(w, r, &input) {
			availability, _ := query.CheckInvitation(r.Context(), input.Code)
			web.Write(w, availabilityReply(availability))
		}
	}
	reject := func(w http.ResponseWriter) {
		web.Write(w, Reply{Message: "管理员以邀请码查询用户失败，管理员验证失败", User: struct{}{}})
	}
	lookup := guard.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, _ Subject) (func(), bool) {
		code := r.URL.Query().Get("invitationCode")
		if code == "" || cookies.Read(r).Token == "" {
			web.Write(w, Reply{Message: "管理员以邀请码查询用户失败，参数不合法", User: struct{}{}})
			return nil, false
		}
		return func() { web.Write(w, assigneeReply(query.InvitationUser(r.Context(), code))) }, true
	})
	for _, route := range []struct {
		method, path string
		handle       http.HandlerFunc
	}{
		{"POST", "/user/createInvitationCode", withUID(func(ctx context.Context, uid int64, token string) Reply {
			return issueReply(ctx, issue.CreateInvitation(ctx, uid, token))
		})}, {"GET", "/user/myInvitationCode", withUID(func(ctx context.Context, uid int64, token string) Reply {
			return listReply(query.MyInvitations(ctx, uid, token))
		})},
		{"POST", "/user/checkInvitationCode", check}, {"GET", "/user/getUserByInvitationCode", lookup},
	} {
		id := route.method + " " + route.path
		if err := routes.AddRoute(transport.Route{ID: id, Method: route.method, Path: route.path, OperationOwner: "accounts", OperationName: id, Handle: route.handle}); err != nil {
			return err
		}
	}
	return nil
}
