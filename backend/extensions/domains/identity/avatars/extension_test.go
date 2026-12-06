package avatars

import (
	"context"
	"net/http"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type routeSink struct{ routes []transport.Route }

func (s *routeSink) AddRoute(r transport.Route) error {
	s.routes = append(s.routes, r)
	return nil
}

type noopGuard struct{}

func (noopGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, access.Principal{}) }
}

func (noopGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, access.Principal{}) }
}

type noopSigner struct{}

func (noopSigner) AvatarUpload(context.Context, int64) (string, string, error) { return "", "", nil }

type noopResponder struct{}

func (noopResponder) OK(http.ResponseWriter, *http.Request, any, ...*transport.Meta)      {}
func (noopResponder) Created(http.ResponseWriter, *http.Request, any, ...*transport.Meta) {}
func (noopResponder) NoContent(http.ResponseWriter, *http.Request)                        {}
func (noopResponder) Error(http.ResponseWriter, *http.Request, transport.ErrorSpec)       {}
func (noopResponder) Decode(http.ResponseWriter, *http.Request, any) bool                 { return true }

func TestBindHTTPRegistersModernRoute(t *testing.T) {
	sink := &routeSink{}
	if err := BindHTTP(HTTPInputs{Routes: sink, Guard: noopGuard{}, Images: noopSigner{}, Responder: noopResponder{}}); err != nil {
		t.Fatal(err)
	}
	if len(sink.routes) != 1 || sink.routes[0].Path != "/api/v1/avatars/upload-sessions" || sink.routes[0].Method != http.MethodPost {
		t.Fatalf("unexpected route: %+v", sink.routes)
	}
}
