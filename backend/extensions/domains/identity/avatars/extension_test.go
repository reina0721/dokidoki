package avatars

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type capture struct {
	route transport.Route
	err   error
}

func (c *capture) AddRoute(r transport.Route) error { c.route = r; return c.err }
func TestBindingPreservesAvatarOperationAndPropagatesConflicts(t *testing.T) {
	c := new(capture)
	if err := RegisterHTTP(c, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	r := c.route
	if r.ID != "GET /user/avatar/preUpload" || r.Method != "GET" || r.Path != "/user/avatar/preUpload" || r.OperationOwner != "avatar" || r.OperationName != r.ID || r.Handle == nil {
		t.Fatal(r)
	}
	c.err = errors.New("path already owned")
	if err := RegisterHTTP(c, nil, nil, nil, nil); !errors.Is(err, c.err) {
		t.Fatal(err)
	}
}
