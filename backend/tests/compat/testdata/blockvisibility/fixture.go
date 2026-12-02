// Package blockvisibility exposes the selected visibility provider to consumer tests.
package blockvisibility

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

func New(t *testing.T, db blocking.Database, identity blocking.Identity) api.Visibility {
	t.Helper()
	v, err := blocking.RegisterVisibility(db, identity)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
