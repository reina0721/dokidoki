package httpapi

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Signer interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}
type Cookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
	DecimalPrefix(string) (int64, bool)
}
type JSON interface {
	Encode(http.ResponseWriter, any)
}

func PreUpload(identity Identity, images Signer, cookie Cookies, codec JSON) http.HandlerFunc {
	return AdmitUpload(identity, images, cookie, codec, nil)
}

func AdmitUpload(identity Identity, images Signer, cookie Cookies, codec JSON, policy admission.Policy) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookies := cookie.Read(r)
		uid, ok := cookie.DecimalPrefix(cookies.UID)
		var response struct {
			Success  bool   `json:"success"`
			Message  string `json:"message"`
			URL      string `json:"userAvatarUploadSignedUrl,omitempty"`
			Filename string `json:"userAvatarFilename,omitempty"`
		}
		response.Message = "上传失败，无法获取上传权限"
		if ok && cookies.Token != "" {
			if valid, err := identity.ValidSession(r.Context(), Subject{UID: &uid}, cookies.Token); err == nil && valid {
				release, admitted := admission.BeginSigning(r.Context(), policy, admission.VerifiedUID(uid))
				if !admitted {
					transport.ReportResult(r.Context(), transport.BusinessFailure)
					codec.Encode(w, response)
					return
				}
				defer release()
				signed, name, err := images.AvatarUpload(r.Context(), uid)
				if err != nil {
					response.Message = "上传失败，无法生成图片上传 URL，请重新上传头像"
				} else {
					response.Success = true
					response.Message = "准备开始上传头像"
					response.URL = signed
					response.Filename = name
				}
			}
		}
		codec.Encode(w, response)
	}
}
