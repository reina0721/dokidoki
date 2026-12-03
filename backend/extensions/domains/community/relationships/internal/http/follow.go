package http

import (
	"context"
	"math"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type CookieValues = struct{ UID, UUID, Token, Email, BootstrapHint string }
type Cookies interface {
	Read(*http.Request) CookieValues
	DecimalPrefix(string) (int64, bool)
}
type JSON interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Write(http.ResponseWriter, any)
}

func addRoute(out transport.Routes, method, path string, h http.HandlerFunc) error {
	id := method + " " + path
	return out.AddRoute(transport.Route{ID: id, Method: method, Path: path, OperationOwner: "feed", OperationName: id, Handle: h})
}
func followUID(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if math.Trunc(n) == n && math.Abs(n) <= float64(1<<53-1) {
			return int64(n), true
		}
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

type Guard interface {
	AllowTarget(http.ResponseWriter, *http.Request, Subject) bool
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
}
type Mutations interface {
	Target(context.Context, int64) (string, error)
	Follow(context.Context, string, string, int64, bool) relations.Change
}
type Pages interface {
	Stats(context.Context, int64) relations.Totals
	List(context.Context, string, string, int64, int64, int64, bool) relations.Page
}

func RegisterFollow(out transport.Routes, s Mutations, auth Guard, cookies Cookies, codec JSON) error {
	preflight := func(w http.ResponseWriter, r *http.Request) (int64, bool) {
		var body map[string]any
		ok := codec.Read(w, r, &body)
		if !ok {
			return 0, false
		}
		var target Subject
		if v, ok := followUID(body["followingUid"]); ok {
			target.UID = &v
		}
		if !auth.AllowTarget(w, r, target) {
			return 0, false
		}
		if target.UID == nil || *target.UID <= 0 {
			codec.Write(w, FeedReply{Message: "关注用户失败：参数不合法。"})
			return 0, false
		}
		uuid, err := s.Target(r.Context(), *target.UID)
		if err == nil && uuid == cookies.Read(r).UUID {
			codec.Write(w, FeedReply{Message: "关注用户失败：不能自己关注自己。"})
			return 0, false
		}
		return *target.UID, true
	}
	reject := func(w http.ResponseWriter) { codec.Write(w, FeedReply{Message: "关注用户失败，非法用户"}) }
	following := auth.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, actor Subject) (func(), bool) {
		uid, ok := preflight(w, r)
		if !ok {
			return nil, false
		}
		return func() {
			codec.Write(w, renderChange(r.Context(), s.Follow(r.Context(), actor.UUID, cookies.Read(r).Token, uid, false)))
		}, true
	})
	if err := addRoute(out, "POST", "/feed/following", transport.CookieMutation(following)); err != nil {
		return err
	}
	return addRoute(out, "POST", "/feed/unfollowing", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		ok := codec.Read(w, r, &body)
		if !ok {
			return
		}
		target, _ := followUID(body["unfollowingUid"])
		c := cookies.Read(r)
		codec.Write(w, renderChange(r.Context(), s.Follow(r.Context(), c.UUID, c.Token, target, true)))
	})
}
