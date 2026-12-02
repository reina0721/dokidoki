package guard

import (
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/subject"
	"net/http"
)

// Guard calls prepare after path authorization. Only action receives the verified
// subject and the prepared input. Rejection responses belong to the route.
func Guard[T any](a *Auth, by SubjectSource, reject func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request) (T, bool), action func(http.ResponseWriter, *http.Request, subject.AccountSubject, T)) http.HandlerFunc {
	return a.protect(by, reject, func(w http.ResponseWriter, r *http.Request, s subject.AccountSubject) (func(), bool) {
		var input T
		if prepare != nil {
			var ok bool
			if input, ok = prepare(w, r); !ok {
				return nil, false
			}
		}
		return func() { action(w, r, s, input) }, true
	})
}

// Protect separates route input validation from execution after session proof.
func (a *Auth) Protect(byUID bool, reject func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request, subject.AccountSubject) (func(), bool)) http.HandlerFunc {
	by := ByUUID
	if byUID {
		by = ByUID
	}
	return a.protect(by, reject, prepare)
}
func (a *Auth) protect(by SubjectSource, reject func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request, subject.AccountSubject) (func(), bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := a.permit(w, r, by)
		if !ok {
			return
		}
		action, ok := prepare(w, r, s)
		if !ok {
			return
		}
		token := cookie.CookieValue(r, "token")
		if token != "" {
			if valid, err := a.ValidSession(r.Context(), s, token); err == nil && valid {
				action()
				return
			}
		}
		reject(w)
	}
}

// Guard protects a route that needs no input preparation before verification.
func (a *Auth) Guard(by SubjectSource, reject func(http.ResponseWriter), action func(http.ResponseWriter, *http.Request, subject.AccountSubject)) http.HandlerFunc {
	return Guard(a, by, reject, nil, func(w http.ResponseWriter, r *http.Request, subject subject.AccountSubject, _ struct{}) {
		action(w, r, subject)
	})
}
