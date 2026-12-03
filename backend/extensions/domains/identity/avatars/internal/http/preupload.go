package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/avatars/internal/upload"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type Subject = upload.Subject
type Identity = upload.Identity
type Signer = upload.Signer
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
		var subject *int64
		if ok {
			subject = &uid
		}
		upload.Prepare(r.Context(), identity, images, policy, subject, cookies.Token, func(result upload.Result) {
			var response struct {
				Success  bool   `json:"success"`
				Message  string `json:"message"`
				URL      string `json:"userAvatarUploadSignedUrl,omitempty"`
				Filename string `json:"userAvatarFilename,omitempty"`
			}
			switch result.Decision {
			case upload.Ready:
				response.Success = true
				response.Message = "准备开始上传头像"
				response.URL, response.Filename = result.URL, result.Filename
			case upload.SigningFailed:
				response.Message = "上传失败，无法生成图片上传 URL，请重新上传头像"
			default:
				response.Message = "上传失败，无法获取上传权限"
				if result.Decision == upload.SigningDenied {
					transport.ReportResult(r.Context(), transport.BusinessFailure)
				}
			}
			codec.Encode(w, response)
		})
	}
}
