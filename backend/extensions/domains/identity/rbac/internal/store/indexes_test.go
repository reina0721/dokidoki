package store

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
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

type stubAccountDirectory map[string]AccountSummary

func (s stubAccountDirectory) ByAccountID(_ context.Context, accountID string) (AccountSummary, bool, error) {
	v, ok := s[accountID]
	return v, ok, nil
}
func (s stubAccountDirectory) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	for _, v := range s {
		if v.UID == uid {
			return v, true, nil
		}
	}
	return AccountSummary{}, false, nil
}
func (s stubAccountDirectory) BatchByAccountIDs(_ context.Context, accountIDs []string) (map[string]AccountSummary, error) {
	out := make(map[string]AccountSummary, len(accountIDs))
	for _, id := range accountIDs {
		if v, ok := s[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (s stubAccountDirectory) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := make(map[int64]AccountSummary, len(uids))
	for _, uid := range uids {
		for _, v := range s {
			if v.UID == uid {
				out[uid] = v
			}
		}
	}
	return out, nil
}

func TestRolesLookupPermissionDirectReflectsImmediateRevocation(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.rbac", Schema())
	r := &RBAC{Store: ds}
	if _, err := r.CreatePermission(ctx, api.PermissionRecord{
		PermissionID: "perm-sec", Code: "admin.secrets.read", Category: "admin", CreatorID: "actor", EditorID: "actor", CreatedAt: 1, EditedAt: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateRole(ctx, api.RoleRecord{
		RoleID: "r-admin", Name: "admin", CreatorID: "actor", EditorID: "actor", CreatedAt: 1, EditedAt: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetRolePermissions(ctx, "r-admin", "actor", []string{"admin.secrets.read"}, 2); err != nil {
		t.Fatal(err)
	}
	accounts := stubAccountDirectory{
		"acct-1": {AccountID: "acct-1", UID: 1001, Roles: []string{"admin"}},
	}
	roles, err := NewRoles(ds, accounts, nil)
	if err != nil {
		t.Fatal(err)
	}
	principal := access.Principal{AccountID: "acct-1"}
	allowed, err := roles.LookupPermissionDirect(ctx, principal, "admin.secrets.read")
	if err != nil || !allowed {
		t.Fatalf("expected allowed before revocation, got allowed=%t err=%v", allowed, err)
	}
	if _, err := r.SetRolePermissions(ctx, "r-admin", "actor", nil, 3); err != nil {
		t.Fatal(err)
	}
	allowed, err = roles.LookupPermissionDirect(ctx, principal, "admin.secrets.read")
	if err != nil || allowed {
		t.Fatalf("expected immediate denial after revocation, got allowed=%t err=%v", allowed, err)
	}
}
