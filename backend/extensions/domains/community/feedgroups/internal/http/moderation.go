package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (h Handler) route(action FeedGroupAction, protected bool) http.HandlerFunc {
	prepare := groupPreflight(h.JSON, action, h.Validator)
	reject := func(w http.ResponseWriter) { h.JSON.Write(w, action.InvalidSession()) }
	if protected {
		return h.Guard.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, subject Subject) (func(), bool) {
			in, ok := prepare(w, r)
			if !ok {
				return nil, false
			}
			return func() { h.respond(w, r, subject, action, in) }, true
		})
	}
	return func(w http.ResponseWriter, r *http.Request) {
		in, ok := prepare(w, r)
		if !ok {
			return
		}
		c := h.Cookies.Read(r)
		subject := Subject{UUID: c.UUID}
		ok, err := h.Identity.ValidSession(r.Context(), subject, c.Token)
		if err != nil || !ok {
			result := transport.BusinessFailure
			if err != nil {
				result = transport.Failure(err)
			}
			transport.ReportResult(r.Context(), result)
			reject(w)
			return
		}
		if (action == GroupRemove || action == GroupDelete) && !admission.AllowOrigin(r.Context(), h.Admission, admission.Guarded) {
			transport.ReportResult(r.Context(), transport.BusinessFailure)
			reject(w)
			return
		}
		h.respond(w, r, subject, action, in)
	}
}
