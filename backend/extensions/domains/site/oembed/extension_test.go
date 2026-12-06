package oembed

import (
	"net/http"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type routeSink struct{ ids []string }

func (r *routeSink) AddRoute(rt transport.Route) error {
	r.ids = append(r.ids, rt.ID)
	return nil
}

type schemaSink struct{ items []runtimecfg.SchemaSpec }

func (s *schemaSink) AddSchema(spec runtimecfg.SchemaSpec) error {
	s.items = append(s.items, spec)
	return nil
}

type dummyResponder struct{}

func (dummyResponder) OK(http.ResponseWriter, *http.Request, any, ...*transport.Meta)      {}
func (dummyResponder) Created(http.ResponseWriter, *http.Request, any, ...*transport.Meta) {}
func (dummyResponder) NoContent(http.ResponseWriter, *http.Request)                       {}
func (dummyResponder) Error(http.ResponseWriter, *http.Request, transport.ErrorSpec)      {}
func (dummyResponder) Decode(http.ResponseWriter, *http.Request, any) bool                { return false }

func TestRegisterHTTPContributesRoutesAndRuntimeCfgSchema(t *testing.T) {
	var routes routeSink
	var schemas schemaSink
	if err := RegisterHTTP(HTTPInputs{
		Providers: NewProviders(),
		Responder: dummyResponder{},
		Schemas:   &schemas,
		Routes:    &routes,
	}); err != nil {
		t.Fatalf("RegisterHTTP failed: %v", err)
	}
	if len(routes.ids) != 3 {
		t.Fatalf("expected 3 routes, got %v", routes.ids)
	}
	if len(schemas.items) != 1 || schemas.items[0].Namespace != "oembed" || len(schemas.items[0].Fields) != 5 {
		t.Fatalf("unexpected oembed schema contribution: %+v", schemas.items)
	}
}
