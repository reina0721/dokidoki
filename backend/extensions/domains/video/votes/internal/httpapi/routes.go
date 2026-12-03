package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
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

func Register(out transport.Routes, service ballot.Ballot, auth Guard, cookies Cookies, codec JSON) error {
	for _, r := range []struct {
		method, path string
		direction    ballot.Direction
		action       ballot.Action
	}{
		{"POST", "/video/upvote", ballot.Up, ballot.Cast}, {"POST", "/video/downvote", ballot.Down, ballot.Cast},
		{"DELETE", "/video/upvote/cancel", ballot.Up, ballot.Cancel}, {"DELETE", "/video/downvote/cancel", ballot.Down, ballot.Cancel},
	} {
		_, action := actionLabels(r.direction, r.action)
		reject := func(w http.ResponseWriter) {
			codec.Encode(w, map[string]any{"success": false, "message": action + "失败，用户校验未通过"})
		}
		handler := auth.Protect(false, reject, func(w http.ResponseWriter, req *http.Request, actor Subject) (func(), bool) {
			id, ok := voteID(w, req, cookies, codec, action)
			if !ok {
				return nil, false
			}
			return func() {
				codec.Write(w, Render(service.Change(req.Context(), id, actor.UUID, cookies.Read(req).Token, r.direction, r.action)))
			}, true
		})
		name := r.method + " " + r.path
		if err := out.AddRoute(transport.Route{ID: name, Method: r.method, Path: r.path, OperationOwner: "video-vote", OperationName: name, Handle: transport.CookieMutation(handler)}); err != nil {
			return err
		}
	}
	return nil
}
