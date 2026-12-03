package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	"net/http"
)

func (h ManagementHandlers) upload() http.HandlerFunc {
	return h.Guard.Protect(true, rejected(h.JSON, "上传视频失败，用户校验未通过"), func(w http.ResponseWriter, r *http.Request, actor read.Subject) (func(), bool) {
		return prepared(w, r, h.JSON, "上传时携带的参数不正确或搜索引擎客户端未连接", func(body uploadInput) (func(), bool) {
			in := body.submission()
			if !h.Service.PrepareVideoUpload(&in) {
				return nil, false
			}
			return func() {
				h.JSON.Write(w, renderUpload(r.Context(), h.Service.Upload(r.Context(), *actor.UID, h.Cookies.Read(r).Token, in)))
			}, true
		})
	})
}
