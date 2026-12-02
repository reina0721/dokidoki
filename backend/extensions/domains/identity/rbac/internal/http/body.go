package endpoint

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

func rbacBody[T interface{ object() audit.Reference }](h Handler, op audit.Action, reject func(http.ResponseWriter), prepare func(*T) *Response, action func(context.Context, string, T) Response) http.HandlerFunc {
	parse := func(w http.ResponseWriter, r *http.Request) (T, bool) {
		var body T
		typed, ok := h.JSON.Decode(w, r, &body, true)
		if !ok {
			return body, false
		}
		input := &body
		if !typed {
			input = nil
		}
		if rejected := prepare(input); rejected != nil {
			h.JSON.Encode(w, *rejected)
			return body, false
		}
		return body, true
	}
	return transport.CookieMutation(h.Guard.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, actor store.Subject) (func(), bool) {
		body, ok := parse(w, r)
		if !ok {
			audit.Emit(r.Context(), h.Audit, audit.Event{Action: op, Outcome: audit.Denied})
			return nil, false
		}
		// Protect invokes this closure only after the token proves the actor.
		return func() {
			reply := action(r.Context(), actor.UUID, body)
			audit.Emit(r.Context(), h.Audit, audit.Event{Action: op, Actor: audit.UUID(actor.UUID), Object: body.object(), Outcome: reply.Disposition})
			h.JSON.Encode(w, reply)
		}, true
	}))
}
