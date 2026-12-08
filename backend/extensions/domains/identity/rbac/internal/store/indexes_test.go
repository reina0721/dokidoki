package store

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestRBACSchemaUniqueConstraintsAndManagementFlow(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.rbac", Schema())
	r := &RBAC{Store: ds}

	if _, err := r.CreatePermission(ctx, api.PermissionRecord{
		PermissionID: "perm-1",
		Code:         "admin.same",
		Category:     "admin",
		CreatorID:    "actor",
		EditorID:     "actor",
		CreatedAt:    100,
		EditedAt:     100,
	}); err != nil {
		t.Fatalf("CreatePermission: %v", err)
	}
	if _, err := r.CreatePermission(ctx, api.PermissionRecord{
		PermissionID: "perm-2",
		Code:         "admin.same",
		CreatorID:    "actor",
		EditorID:     "actor",
		CreatedAt:    101,
		EditedAt:     101,
	}); !errors.Is(err, api.ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate on duplicate apiPath, got %v", err)
	}

	if _, err := r.CreateRole(ctx, api.RoleRecord{
		RoleID:    "role-1",
		Name:      "admin",
		CreatorID: "actor",
		EditorID:  "actor",
		CreatedAt: 100,
		EditedAt:  100,
	}); err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	updated, err := r.SetRolePermissions(ctx, "role-1", "actor", []string{"admin.same"}, 105)
	if err != nil || len(updated.Permissions) != 1 || updated.Permissions[0] != "admin.same" {
		t.Fatalf("SetRolePermissions: %+v err=%v", updated, err)
	}

	perms, total, err := r.ListPermissions(ctx, api.SearchQuery{Query: "SAME", Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(perms) != 1 || !perms[0].Assigned {
		t.Fatalf("ListPermissions expected assigned=true: total=%d perms=%+v err=%v", total, perms, err)
	}

	if err := r.DeletePermission(ctx, "perm-1"); !errors.Is(err, api.ErrRBACAssigned) {
		t.Fatalf("expected ErrRBACAssigned when deleting assigned permission, got %v", err)
	}

	// Ensure rollback kept perm-1 intact.
	n, err := ds.Collection(rbacPaths).Count(ctx, datastore.Eq("apiPathUuid", "perm-1"))
	if err != nil || n != 1 {
		t.Fatalf("expected perm-1 preserved after rollback, count=%d err=%v", n, err)
	}
}
