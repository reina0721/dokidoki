// Package contentpolicy connects focused consumer tests to the selected blocking facts provider.
package contentpolicy

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

type Inputs = blocking.VisibilityInputs

func New(t testing.TB, in Inputs) api.ContentPolicy {
	t.Helper()
	policy, err := blocking.BindContentPolicy(in)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}
