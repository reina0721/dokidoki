package paths

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"testing"
)

func TestMissingIdentityDoesNotWrite(t *testing.T) {
	r := CreatePath(nil, t.Context(), "actor", Input{}, nil, nil)
	if r.Code != result.PathMissing {
		t.Fatal(r)
	}
}
