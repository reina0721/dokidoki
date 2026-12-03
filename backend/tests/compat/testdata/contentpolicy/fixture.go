// Package contentpolicy connects focused consumer tests to the selected blocking facts provider.
package contentpolicy

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"testing"
)

func New(t testing.TB, db blocking.Database, identity blocking.Identity) api.ContentPolicy {
	t.Helper()
	policy, err := blocking.BindContentPolicy(blocking.VisibilityInputs{Database: db, Accounts: identity})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}
