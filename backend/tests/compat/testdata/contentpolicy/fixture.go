// Package contentpolicy connects focused consumer tests to the selected blocking facts provider.
package contentpolicy

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	blockmongo "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"testing"
)

func New(t testing.TB, db blockmongo.Database, identity blocking.Identity) api.ContentPolicy {
	t.Helper()
	rules, err := blockmongo.BindRules(db)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := blocking.BindContentPolicy(blocking.VisibilityInputs{Rules: rules, Accounts: identity})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}
