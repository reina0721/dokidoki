package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/avatars/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/avatars/internal/upload"
)

type Guard interface {
	RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Signer = upload.Signer

type uploadGrant struct {
	UploadURL string `json:"uploadUrl"`
	AssetKey  string `json:"assetKey"`
}

func Handler(guard Guard, images Signer, resp transport.Responder, policy admission.Policy) http.HandlerFunc {
	return guard.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, principal access.Principal) {
		result := upload.CreateSession(r.Context(), principal, images, policy)
		switch result.Decision {
		case upload.Ready:
			transport.ReportResult(r.Context(), transport.Succeeded)
			w.Header().Set("Cache-Control", "no-store")
			resp.Created(w, r, uploadGrant{UploadURL: result.UploadURL, AssetKey: result.AssetKey})
		case upload.SigningDenied:
			transport.WriteRetryAfterError(resp, w, r, locales.Catalog(), http.StatusTooManyRequests, result.RetryAfterSeconds, "avatars.signing_denied", nil)
		default:
			if result.Cause != nil {
				transport.ReportResult(r.Context(), transport.Failure(result.Cause))
			}
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "avatars.signing_failed", nil)
		}
	})
}
