// Package profileprojection supplies the native profile read model for legacy repository tests.
package profileprojection

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

type Backend interface {
	profiles.Database
	profiles.Documents
}

func New(t *testing.T, db Backend) api.Projection {
	t.Helper()
	view, err := profiles.RegisterRead(db, db)
	if err != nil {
		t.Fatal(err)
	}
	return view
}
