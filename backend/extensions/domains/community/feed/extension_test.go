package feed

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type recordedRoute struct{ transport.Route }

var errClosed = errors.New("route sink closed")

func (s *recordedRoute) AddRoute(r transport.Route) error { s.Route = r; return errClosed }

func TestContentBindingPreservesTheOriginalOperation(t *testing.T) {
	s := &recordedRoute{}
	if err := RegisterHTTP(Inputs{Routes: s}); !errors.Is(err, errClosed) {
		t.Fatalf("missing contribution error: %v", err)
	}
	if s.Path != "/feed/getFeedContent" || s.Method != "GET" || s.OperationOwner != "feed" || s.OperationName != s.ID || s.Handle == nil {
		t.Fatal(s.Route)
	}
}
