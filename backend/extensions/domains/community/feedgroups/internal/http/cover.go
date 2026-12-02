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
	reply := h.Cover(r.Context(), owner)
	if reply == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	reply.write(r.Context(), w, h.JSON)
}
