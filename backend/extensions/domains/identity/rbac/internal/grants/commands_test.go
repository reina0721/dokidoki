package grants

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"testing"
)

func TestMissingIdentityDoesNotWrite(t *testing.T) {
	r := SetUserRoles(nil, t.Context(), "actor", Input{}, nil)
	if r.Code != result.SubjectMissing {
		t.Fatal(r)
	}
}
