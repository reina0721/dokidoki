package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/review"
)

func (h Handlers) rotation() http.HandlerFunc {
	slot := make(chan struct{}, 1)
	reject := h.rejectSession("管理员重置所有用户的 userDataBootstrapHint 时失败，非法用户")
	finish := func(w http.ResponseWriter, r *http.Request, actor identity.Subject, reply profile.Outcome) {
		audit.Emit(r.Context(), h.Audit, audit.Event{Action: audit.Define("profiles.admin.rotate"), Actor: audit.UUID(actor.UUID), Outcome: reply.Disposition})
		h.write(w, reply)
	}
	run := func(w http.ResponseWriter, r *http.Request, actor identity.Subject) {
		finish(w, r, actor, h.Review.Rotate(r.Context()))
	}
	recheck := h.simpleGuard(reject, run)
	return func(w http.ResponseWriter, r *http.Request) {
		enter := h.simpleGuard(reject, func(w http.ResponseWriter, _ *http.Request, actor identity.Subject) {
			canceled := func() {
				err := r.Context().Err()
				transport.ReportResult(r.Context(), transport.Failure(err))
				finish(w, r, actor, review.RotationFailure(err))
			}
			if r.Context().Err() != nil {
				canceled()
				return
			}
			select {
			case slot <- struct{}{}:
				defer func() { <-slot }()
				run(w, r, actor)
				return
			default:
			}
			select {
			case <-r.Context().Done():
				canceled()
				return
			case slot <- struct{}{}:
				defer func() { <-slot }()
			}
			if r.Context().Err() != nil {
				canceled()
				return
			}
			// A queued operator's role or session may have been revoked. The original
			// request carries the same identity, without repeating cookie admission.
			recheck(w, r)
		})
		transport.CookieMutation(enter).ServeHTTP(w, r)
	}
}
