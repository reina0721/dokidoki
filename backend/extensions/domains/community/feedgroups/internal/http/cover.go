package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (h Handler) writeCover(w http.ResponseWriter, r *http.Request, owner string) {
	release, allow := admission.BeginSigning(r.Context(), h.Admission, admission.VerifiedUUID(owner))
	if !allow {
		transport.ReportResult(r.Context(), transport.BusinessFailure)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	defer release()
	grant := h.Cover(r.Context(), owner)
	if grant.Err != nil || grant.URL == "" {
		result := transport.DependencyFailure
		if grant.Err != nil {
			result = transport.Failure(grant.Err)
		}
		transport.ReportResult(r.Context(), result)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	reply := GroupCover.Reply(" 成功", true)
	reply.Result = map[string]string{"fileName": grant.FileName, "signedUrl": grant.URL}
	reply.write(r.Context(), w, h.JSON)
}
