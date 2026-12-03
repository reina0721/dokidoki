package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	"net/http"
)

type ManagementGuard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, read.Subject) (func(), bool)) http.HandlerFunc
}
type ManagementHandlers struct {
	Service publication.Service
	Cookies VideoCookies
	JSON    VideoCodec
	Guard   ManagementGuard
}

func (h ManagementHandlers) Register(out transport.Routes) error {
	for _, r := range []struct {
		method, path string
		handle       http.HandlerFunc
	}{
		{"POST", "/video/upload", transport.CookieMutation(h.upload())}, {"GET", "/video/pending", h.pending()}, {"DELETE", "/video/delete", transport.CookieMutation(h.review(true))}, {"POST", "/video/pending/approved", transport.CookieMutation(h.review(false))},
	} {
		if err := videoRoute(out, "video-management", r.method, r.path, r.handle); err != nil {
			return err
		}
	}
	return nil
}
func (h ManagementHandlers) pending() http.HandlerFunc {
	return h.Guard.Protect(true, func(w http.ResponseWriter) {
		h.JSON.Encode(w, pendingReply{Message: "获取待审核视频列表失败，用户校验失败！", Videos: []map[string]any{}})
	}, func(w http.ResponseWriter, r *http.Request, actor read.Subject) (func(), bool) {
		return func() {
			h.JSON.Write(w, renderPending(r.Context(), h.Service.Pending(r.Context(), actor.UID)))
		}, true
	})
}
func (h ManagementHandlers) review(remove bool) http.HandlerFunc {
	invalid, sessionFailure := "通过一个待审核视频失败，参数校验失败", "通过一个待审核视频失败，用户校验失败！"
	if remove {
		invalid, sessionFailure = "删除一个视频失败，参数不合法", "删除一个视频失败，非法用户！"
	}
	return h.Guard.Protect(true, rejected(h.JSON, sessionFailure), func(w http.ResponseWriter, r *http.Request, actor read.Subject) (func(), bool) {
		return prepared(w, r, h.JSON, invalid, func(in videoIDInput) (func(), bool) {
			if !(in.VideoID > 0) {
				return nil, false
			}
			if remove && !h.Service.Indexed() {
				transport.ReportResult(r.Context(), transport.DependencyFailure)
				return nil, false
			}
			return func() {
				reply := h.Service.Review(r.Context(), *actor.UID, h.Cookies.Read(r).Token, in.VideoID, remove)
				h.JSON.Write(w, renderReview(r.Context(), reply))
			}, true
		})
	})
}
