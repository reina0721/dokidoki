package httpapi

import (
	"context"
	"net/http"
)

type CoverIdentity interface {
	ValidSession(context.Context, TransferSubject, string) (bool, error)
}
type TransferCookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
	DecimalPrefix(string) (int64, bool)
}
type CoverSigner interface {
	VideoCover(context.Context, int64) (string, string, error)
}
type CoverJSON interface {
	Write(http.ResponseWriter, any)
}

func CoverUpload(identity CoverIdentity, cookies TransferCookies, images CoverSigner, codec CoverJSON) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		credentials := cookies.Read(r)
		uid, ok := cookies.DecimalPrefix(credentials.UID)
		if ok && credentials.Token != "" {
			ok, _ = identity.ValidSession(r.Context(), TransferSubject{UID: &uid}, credentials.Token)
		} else {
			ok = false
		}
		if !ok {
			codec.Write(w, map[string]any{"success": false, "message": "获取视频封面图上传预签名 URL 失败，用户校验未通过"})
			return
		}
		signed, name, err := images.VideoCover(r.Context(), uid)
		if err != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		codec.Write(w, map[string]any{"success": true, "message": "获取视频封面图上传预签名 URL 成功", "result": map[string]string{"fileName": name, "signedUrl": signed}})
	}
}
