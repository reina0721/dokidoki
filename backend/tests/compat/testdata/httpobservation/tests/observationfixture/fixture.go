// Package observationfixture only injects the caller's boundary doubles into
// an isolated, extcatalog-generated product selection.
package observationfixture

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/httpbasic"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/httpobserved"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

type Subject = observationinputs.Subject
type Subjects = observationinputs.Sessions
type CredentialStore = observationinputs.Store
type Sources = observationinputs.Sources
type JSON = observationinputs.JSON

func Build(log *slog.Logger, routes ...transport.Route) (http.Handler, host.Unit, error) {
	return build(httpbasic.Catalog(), &observationinputs.Instance{Logger: log, Extra: routes})
}
func BuildObserved(log *slog.Logger, o telemetry.Observer, src Sources, routes ...transport.Route) (http.Handler, host.Unit, error) {
	return build(httpobserved.Catalog(), &observationinputs.Instance{Logger: log, Observer: o, Sources: src, Extra: routes})
}
func build(c assemble.Catalog, in *observationinputs.Instance) (http.Handler, host.Unit, error) {
	install := c.NewBindings
	c.NewBindings = func(c *assemble.Catalog) {
		install(c)
		c.Bindings["system.http.fixture-instance"] = func(s *assemble.Scope) error {
			return assemble.Provide(s, "test.observation", 1, in)
		}
	}
	_, err := assemble.Build(context.Background(), c, func(context.Context, []string) (map[string]string, error) {
		return map[string]string{"SERVER_ENV": "dev", "AWS_SECRET_NAME": "fixture"}, nil
	})
	return in.Handler, in.Listener, err
}
