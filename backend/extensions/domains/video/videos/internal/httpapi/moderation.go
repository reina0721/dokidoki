package httpapi

import (
	"math"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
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
	Audit   audit.Recorder
}

var pendingRead = audit.Define("video.pending.read")
var approveVideo = audit.Define("video.approve")
var deleteVideo = audit.Define("video.delete")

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
		h.JSON.Encode(w, publication.PendingReply{Message: "获取待审核视频列表失败，用户校验失败！", Videos: []map[string]any{}})
	}, func(w http.ResponseWriter, r *http.Request, actor read.Subject) (func(), bool) {
		return func() {
			reply := h.Service.Pending(r.Context())
			if h.Audit != nil {
				event := audit.Event{Action: pendingRead, Outcome: reply.Decision}
				if actor.UID != nil {
					event.Actor = audit.UID(*actor.UID)
				}
				audit.Emit(r.Context(), h.Audit, event)
			}
			h.JSON.Write(w, reply)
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
				if h.Audit != nil {
					event := audit.Event{Action: approveVideo, Actor: audit.UID(*actor.UID), Outcome: reply.Decision}
					if remove {
						event.Action = deleteVideo
					}
					if math.Trunc(in.VideoID) == in.VideoID && in.VideoID <= float64(1<<53-1) {
						event.Object = audit.Ref("video", strconv.FormatInt(int64(in.VideoID), 10))
					}
					audit.Emit(r.Context(), h.Audit, event)
				}
				h.JSON.Write(w, reply)
			}, true
		})
	})
}
