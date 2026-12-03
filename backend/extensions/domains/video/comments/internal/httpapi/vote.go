package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	"net/http"
)

func (h handlers) votes(out transport.Routes) error {
	for _, r := range []struct {
		method, path string
		down, active bool
	}{
		{"POST", "/video/comment/upvote", false, true}, {"POST", "/video/comment/downvote", true, true}, {"DELETE", "/video/comment/upvote/cancel", false, false}, {"DELETE", "/video/comment/downvote/cancel", true, false},
	} {
		if err := h.add(out, r.method, r.path, func(w http.ResponseWriter, req *http.Request) {
			in, ok := h.body(w, req)
			if !ok {
				return
			}
			c := h.cookies.Read(req)
			h.json.Write(w, renderVote(req.Context(), h.service.Vote(req.Context(), h.integer(c.UID), c.Token, discussion.Input(in), r.down, r.active)))
		}); err != nil {
			return err
		}
	}
	return nil
}
