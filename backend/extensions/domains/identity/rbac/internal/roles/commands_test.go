package roles

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"testing"
)

func TestMissingIdentityDoesNotWrite(t *testing.T) {
	r := CreateRole(nil, t.Context(), "actor", Input{}, nil, nil)
	if r.Code != result.RoleNameMissing {
		t.Fatal(r)
	}
}
