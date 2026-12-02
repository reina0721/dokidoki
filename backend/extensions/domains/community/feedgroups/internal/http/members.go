package httpapi

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"net/http"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Guard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
}
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Cookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
}
type JSON interface {
	Decode(http.ResponseWriter, *http.Request, any, bool) (bool, bool)
	Write(http.ResponseWriter, any)
}
type Change func(context.Context, FeedGroupAction, string, FeedGroupInput) FeedGroupReply
type Handler struct {
	Admission admission.Policy
	Guard     Guard
	Identity  Identity
	Cookies   Cookies
	JSON      JSON
	Validator DTOValidator
	Members   Change
	Review    Change
	Cover     func(context.Context, string) *FeedGroupReply
	List      func(context.Context, string) FeedGroupReply
}

func (h Handler) Register(out transport.Routes) error {
	for _, r := range []struct {
		method          string
		action          FeedGroupAction
		guardedMutation bool
	}{
		{"POST", GroupCreate, true}, {"POST", GroupAdd, true}, {"POST", GroupRemove, false}, {"DELETE", GroupDelete, false}, {"GET", GroupCover, false},
		{"POST", GroupEdit, true}, {"POST", GroupApprove, true}, {"DELETE", GroupAdminDelete, true}, {"GET", GroupList, false},
	} {
		path := "/feed/" + string(r.action)
		name := r.method + " " + path
		var handler http.Handler = h.route(r.action, r.guardedMutation)
		if r.guardedMutation {
			handler = transport.CookieMutation(handler)
		}
		if err := out.AddRoute(transport.Route{ID: name, Method: r.method, Path: path, OperationOwner: "feed-groups", OperationName: name, Handle: handler}); err != nil {
			return err
		}
	}
	return nil
}
func (h Handler) respond(w http.ResponseWriter, r *http.Request, subject Subject, action FeedGroupAction, in FeedGroupInput) {
	switch action {
	case GroupCreate, GroupAdd, GroupRemove:
		h.Members(r.Context(), action, subject.UUID, in).write(r.Context(), w, h.JSON)
	case GroupList:
		h.List(r.Context(), subject.UUID).write(r.Context(), w, h.JSON)
	case GroupCover:
		h.writeCover(w, r, subject.UUID)
	default:
		h.Review(r.Context(), action, subject.UUID, in).write(r.Context(), w, h.JSON)
	}
}
