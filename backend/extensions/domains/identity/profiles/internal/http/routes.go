package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/review"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/settings"
)

type Handlers struct {
	Policy    admission.Policy
	Audit     audit.Recorder
	Profile   profile.Service
	Settings  settings.Service
	Review    review.Service
	Decisions Decisions
	Cookies   Cookies
	JSON      JSON
}
type routeList struct{ routes []transport.Route }

func (l *routeList) add(method, path string, handler http.HandlerFunc) {
	name := method + " " + path
	l.routes = append(l.routes, transport.Route{ID: name, Method: method, Path: path, OperationOwner: "profiles", OperationName: name, Handle: handler})
}
func (l *routeList) Get(path string, handler http.HandlerFunc) { l.add(http.MethodGet, path, handler) }
func (l *routeList) Post(path string, handler http.HandlerFunc) {
	l.add(http.MethodPost, path, handler)
}
func (l *routeList) mutation(path string, handler http.HandlerFunc) {
	l.Post(path, transport.CookieMutation(handler).ServeHTTP)
}
func (h Handlers) Register(out transport.Routes) error {
	var routes routeList
	h.private(&routes)
	h.public(&routes)
	h.settings(&routes)
	h.moderation(&routes)
	h.reviews(&routes)
	return routes.publish(out)
}
func (h Handlers) RegisterViews(out transport.Routes) error {
	var routes routeList
	h.private(&routes)
	h.reviews(&routes)
	return routes.publish(out)
}
func (h Handlers) RegisterOperations(out transport.Routes) error {
	var routes routeList
	h.public(&routes)
	h.settings(&routes)
	h.moderation(&routes)
	return routes.publish(out)
}
func (routes *routeList) publish(out transport.Routes) error {
	for _, r := range routes.routes {
		if err := out.AddRoute(r); err != nil {
			return err
		}
	}
	return nil
}

func guard[T any](h Handlers, reject func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request) (T, bool), action func(http.ResponseWriter, *http.Request, identity.Subject, T)) http.HandlerFunc {
	return h.Decisions.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, subject identity.Subject) (func(), bool) {
		var input T
		if prepare != nil {
			var ok bool
			input, ok = prepare(w, r)
			if !ok {
				return nil, false
			}
		}
		return func() { action(w, r, subject, input) }, true
	})
}
func (h Handlers) simpleGuard(reject func(http.ResponseWriter), action func(http.ResponseWriter, *http.Request, identity.Subject)) http.HandlerFunc {
	return guard(h, reject, nil, func(w http.ResponseWriter, r *http.Request, s identity.Subject, _ struct{}) { action(w, r, s) })
}
