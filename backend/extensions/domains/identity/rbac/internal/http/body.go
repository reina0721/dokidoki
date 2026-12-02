package endpoint

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"net/http"
)

func rbacBody[T any](h Handler, reject func(http.ResponseWriter), prepare func(*T) *Response, action func(context.Context, string, T) Response) http.HandlerFunc {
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
	return h.Guard.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, actor store.Subject) (func(), bool) {
		body, ok := parse(w, r)
		if !ok {
			return nil, false
		}
		return func() { h.JSON.Encode(w, action(r.Context(), actor.UUID, body)) }, true
	})
}
