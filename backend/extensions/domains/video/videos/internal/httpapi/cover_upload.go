package httpapi

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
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
	return AdmitCover(identity, cookies, images, codec, nil)
}

func AdmitCover(identity CoverIdentity, cookies TransferCookies, images CoverSigner, codec CoverJSON, policy admission.Policy) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		credentials := cookies.Read(r)
		uid, ok := cookies.DecimalPrefix(credentials.UID)
		if ok && credentials.Token != "" {
			var err error
			ok, err = identity.ValidSession(r.Context(), TransferSubject{UID: &uid}, credentials.Token)
			ok = ok && err == nil
			transport.ReportResult(r.Context(), transport.Failure(err))
		} else {
			ok = false
		}
		if !ok {
			transport.ReportResult(r.Context(), transport.BusinessFailure)
			codec.Write(w, map[string]any{"success": false, "message": "获取视频封面图上传预签名 URL 失败，用户校验未通过"})
			return
		}
		release, allow := admission.BeginSigning(r.Context(), policy, admission.VerifiedUID(uid))
		if !allow {
			transport.ReportResult(r.Context(), transport.BusinessFailure)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		defer release()
		signed, name, err := images.VideoCover(r.Context(), uid)
		if err != nil {
			transport.ReportResult(r.Context(), transport.Failure(err))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		transport.ReportResult(r.Context(), transport.Succeeded)
		codec.Write(w, map[string]any{"success": true, "message": "获取视频封面图上传预签名 URL 成功", "result": map[string]string{"fileName": name, "signedUrl": signed}})
	}
}
