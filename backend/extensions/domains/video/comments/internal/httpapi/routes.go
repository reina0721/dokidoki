package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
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
type handlers struct {
	service    discussion.Service
	validation Validator
	auth       Guard
	cookies    Cookies
	json       JSON
}

func (h handlers) add(out transport.Routes, method, path string, fn http.HandlerFunc) error {
	id := method + " " + path
	return out.AddRoute(transport.Route{ID: id, Method: method, Path: path, OperationOwner: "video-comment", OperationName: id, Handle: fn})
}
func (h handlers) integer(value string) int64 {
	v, ok := h.cookies.DecimalPrefix(value)
	if !ok {
		return -1
	}
	return v
}
func (h handlers) body(w http.ResponseWriter, r *http.Request) (Input, bool) {
	var in Input
	typed, ok := h.json.Decode(w, r, &in, true)
	if !typed {
		return Input{}, ok
	}
	return in, ok
}
func (h handlers) guarded(byUID bool, rejection, bad string, valid func(Input) bool, action func(http.ResponseWriter, *http.Request, Subject, Input)) http.HandlerFunc {
	return h.auth.Protect(byUID, func(w http.ResponseWriter) { h.json.Encode(w, map[string]any{"success": false, "message": rejection}) }, func(w http.ResponseWriter, r *http.Request, actor Subject) (func(), bool) {
		var in Input
		typed, ok := h.json.Decode(w, r, &in, true)
		if !ok {
			return nil, false
		}
		if !typed || !valid(in) {
			h.json.Write(w, Reply{Message: bad})
			return nil, false
		}
		return func() { action(w, r, actor, in) }, true
	})
}
func Register(out transport.Routes, s discussion.Service, v Validator, auth Guard, cookies Cookies, codec JSON) error {
	h := handlers{service: s, validation: v, auth: auth, cookies: cookies, json: codec}
	emit := h.guarded(false, "视频评论发送失败，用户校验未通过", "视频评论发送失败，视频评论数据错误", func(in Input) bool { return ValidComment(v, in) }, func(w http.ResponseWriter, r *http.Request, actor Subject, in Input) {
		codec.Write(w, renderEmission(s.EmitComment(r.Context(), actor.UUID, discussion.Input(in))))
	})
	if err := h.add(out, "POST", "/video/comment/emit", transport.CookieMutation(emit).ServeHTTP); err != nil {
		return err
	}
	if err := h.add(out, "GET", "/video/comment", h.list); err != nil {
		return err
	}
	if err := h.votes(out); err != nil {
		return err
	}
	return h.removals(out)
}
func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := h.cookies.DecimalPrefix(q.Get("page"))
	if q.Get("page") == "" {
		page = 1
	}
	size, _ := h.cookies.DecimalPrefix(q.Get("pageSize"))
	c := h.cookies.Read(r)
	h.json.Write(w, renderList(h.service.Comments(r.Context(), h.integer(q.Get("videoId")), page, size, c.UUID, c.Token)))
}
