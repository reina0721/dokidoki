// Package contentpolicy connects focused consumer tests to the selected blocking facts provider.
package contentpolicy

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
)

func New(t testing.TB, db mongoadapters.Database, identity blocking.Identity) api.ContentPolicy {
	t.Helper()
	policy, err := blocking.BindContentPolicy(blocking.VisibilityInputs{Connection: db.Connection(), Accounts: identity})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}
