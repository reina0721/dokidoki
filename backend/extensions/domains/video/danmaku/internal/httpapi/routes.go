package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
	"net/http"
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
	Decode(http.ResponseWriter, *http.Request, any, bool) (bool, bool)
	Write(http.ResponseWriter, any)
	Encode(http.ResponseWriter, any)
}
type Guard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
}

func Register(out transport.Routes, s playback.Service, v Validator, auth Guard, cookies Cookies, codec JSON) error {
	const emit = "/video/danmaku/emit"
	handler := auth.Protect(false, func(w http.ResponseWriter) {
		codec.Encode(w, map[string]any{"success": false, "message": "弹幕发送失败，用户校验未通过"})
	}, func(w http.ResponseWriter, r *http.Request, actor Subject) (func(), bool) {
		var in Input
		typed, ok := codec.Decode(w, r, &in, true)
		if !ok {
			return nil, false
		}
		if !typed || !ValidDanmaku(v, in) {
			codec.Write(w, Reply{Message: "弹幕发送失败，弹幕数据错误"})
			return nil, false
		}
		return func() { codec.Write(w, renderEmission(s.EmitDanmaku(r.Context(), actor.UUID, playback.Input(in)))) }, true
	})
	if err := out.AddRoute(transport.Route{ID: "POST " + emit, Method: "POST", Path: emit, OperationOwner: "danmaku", OperationName: "POST " + emit, Handle: transport.CookieMutation(handler)}); err != nil {
		return err
	}
	const list = "/video/danmaku"
	return out.AddRoute(transport.Route{ID: "GET " + list, Method: "GET", Path: list, OperationOwner: "danmaku", OperationName: "GET " + list, Handle: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := cookies.Read(r)
		uid, ok := cookies.DecimalPrefix(c.UID)
		if !ok {
			uid = -1
		}
		id, ok := cookies.DecimalPrefix(r.URL.Query().Get("videoId"))
		if !ok {
			id = -1
		}
		codec.Write(w, renderListing(s.Danmaku(r.Context(), id, uid, c.BootstrapHint)))
	})})
}
