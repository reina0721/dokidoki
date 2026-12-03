package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	"net/http"
)

func (h handlers) removals(out transport.Routes) error {
	self := func(w http.ResponseWriter, r *http.Request) {
		in, ok := h.body(w, r)
		if !ok {
			return
		}
		c := h.cookies.Read(r)
		h.json.Write(w, renderRemoval(r.Context(), h.service.Remove(r.Context(), h.integer(c.UID), c.Token, discussion.Input(in), false)))
	}
	if err := h.add(out, "DELETE", "/video/comment/deleteSelfComment", self); err != nil {
		return err
	}
	admin := h.guarded(true, "管理员删除视频评论失败，用户校验未通过", "管理员删除视频评论失败，参数不合法", func(in Input) bool { return h.validation.ValidDTO(in, "VideoID", "Route") }, func(w http.ResponseWriter, r *http.Request, actor Subject, in Input) {
		h.json.Write(w, renderRemoval(r.Context(), h.service.Remove(r.Context(), *actor.UID, h.cookies.Read(r).Token, discussion.Input(in), true)))
	})
	return h.add(out, "DELETE", "/video/comment/adminDeleteComment", transport.CookieMutation(admin).ServeHTTP)
}
