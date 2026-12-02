package endpoint

import (
	"context"
	"io"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/grants"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/paths"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/roles"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

type Guard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, store.Subject) (func(), bool)) http.HandlerFunc
}
type Decimal interface{ DecimalPrefix(string) (int64, bool) }
type JSON interface {
	Encode(http.ResponseWriter, any)
	Decode(http.ResponseWriter, *http.Request, any, bool) (bool, bool)
}
type Queries interface {
	ListPaths(context.Context, store.RBACSearch) ([]store.RBACPath, int64, error)
	ListRoles(context.Context, store.RBACSearch) ([]store.RBACRole, int64, error)
}
type Repository interface {
	paths.Commands
	roles.Commands
	grants.Commands
	Queries
}
type Handler struct {
	Clock   clock.Source
	Bytes   io.Reader
	Audit   audit.Recorder
	Store   Repository
	Guard   Guard
	Cookies Decimal
	JSON    JSON
	Colors  Colors
}

func New(store Repository, guard Guard, cookies Decimal, codec JSON, colors Colors) Handler {
	return Handler{Store: store, Guard: guard, Cookies: cookies, JSON: codec, Colors: colors}
}

type route struct {
	method, path string
	handle       http.HandlerFunc
}

func (h Handler) Register(out transport.Routes) error {
	for _, routes := range [][]route{h.paths(), h.roles(), h.grants()} {
		for _, r := range routes {
			id := r.method + " " + r.path
			if err := out.AddRoute(transport.Route{ID: id, Method: r.method, Path: r.path, OperationOwner: "rbac", OperationName: id, Handle: r.handle}); err != nil {
				return err
			}
		}
	}
	return nil
}
func (h Handler) reject(v Response) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { h.JSON.Encode(w, v) }
}
func (h Handler) denied(action string) func(http.ResponseWriter) {
	return h.reject(Response{Message: action + "失败，用户 Token 校验未通过"})
}
func (h Handler) read(operation string, next http.HandlerFunc) http.HandlerFunc {
	return h.Guard.Protect(false, h.denied(operation), func(w http.ResponseWriter, r *http.Request, _ store.Subject) (func(), bool) {
		return func() { next(w, r) }, true
	})
}
