package httpapi

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/cover"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/members"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/review"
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
type Handler struct {
	Admission admission.Policy
	Guard     Guard
	Identity  Identity
	Cookies   Cookies
	JSON      JSON
	Validator DTOValidator
	Members   func(context.Context, members.Action, string, members.Input) members.Change
	Review    func(context.Context, review.Action, string, review.Input) review.Change
	Cover     func(context.Context, string) cover.Grant
	List      func(context.Context, string) list.Groups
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
		h.members(r.Context(), action, subject.UUID, in).write(r.Context(), w, h.JSON)
	case GroupList:
		rows := h.List(r.Context(), subject.UUID)
		reply := GroupList.Reply("成功", true)
		reply.Result = presentGroups(rows.Rows)
		if rows.Err != nil {
			reply = GroupList.Reply("时出错，未知原因", false).Failed(rows.Err)
		}
		reply.write(r.Context(), w, h.JSON)
	case GroupCover:
		h.writeCover(w, r, subject.UUID)
	default:
		h.review(r.Context(), action, subject.UUID, in).write(r.Context(), w, h.JSON)
	}
}

func (h Handler) members(ctx context.Context, action FeedGroupAction, owner string, in FeedGroupInput) FeedGroupReply {
	op := members.Add
	ids := in.MemberIDs
	switch action {
	case GroupRemove:
		op = members.Remove
	case GroupCreate:
		op = members.Create
		ids = in.InitialIDs
	}
	r := h.Members(ctx, op, owner, members.Input{ID: in.ID, Name: in.Name, Cover: in.InitialCover, IDs: ids})
	switch r.State {
	case members.TooManyIDs:
		suffix := "失败，一次性添加的 UID 太多了"
		if op == members.Remove {
			suffix = "失败，一次性移除的 UID 太多了"
		}
		out := action.Reply(suffix, false)
		*out.TooMany = true
		return out
	case members.InvalidMembers:
		return action.Reply("失败，UUID 列表不合法", false)
	case members.GroupMissing:
		return action.Reply("失败，更新的动态列表不存在或者不是由当前用户创建", false)
	case members.GroupFull:
		out := action.Reply("失败，动态分组中用户太多了", false)
		if out.Overload != nil {
			*out.Overload = true
		}
		return out
	case members.Applied:
		if op == members.Create {
			return action.Reply("成功。", true)
		}
		out := action.Reply("成功", true)
		out.Group = presentGroup(r.Group)
		return out
	default:
		return action.Reply("时出错：未知原因。", false).Failed(r.Err)
	}
}
func (h Handler) review(ctx context.Context, action FeedGroupAction, owner string, in FeedGroupInput) FeedGroupReply {
	op := review.Edit
	switch action {
	case GroupDelete:
		op = review.Delete
	case GroupApprove:
		op = review.Approve
	case GroupAdminDelete:
		op = review.AdminDelete
	}
	r := h.Review(ctx, op, owner, review.Input{ID: in.ID, Name: in.Name, Cover: in.Cover})
	switch r.State {
	case review.Missing:
		return action.Reply("失败，更新失败", false)
	case review.Applied:
		out := action.Reply("成功", true)
		out.Group = presentGroup(r.Group)
		return out
	case review.Reviewed:
		return GroupApprove.Reply("成功", false).Completed()
	default:
		suffix := "失败，更新失败"
		if op == review.Delete {
			suffix = "失败，删除失败"
		}
		return action.Reply(suffix, false).Failed(r.Err)
	}
}
