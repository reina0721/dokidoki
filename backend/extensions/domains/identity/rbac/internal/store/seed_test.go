package store

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type recordingRoleWriter struct {
	assigned map[string][]string
}

func (w *recordingRoleWriter) SetRoles(_ context.Context, accountID string, roles []string, _ int64) error {
	if w.assigned == nil {
		w.assigned = map[string][]string{}
	}
	w.assigned[accountID] = append([]string(nil), roles...)
	return nil
}

func TestRBACAutoSeedCatalogIntegrityAndSuperAdminAssignment(t *testing.T) {
	ctx := t.Context()
	cat, err := loadSeedCatalog()
	if err != nil {
		t.Fatalf("loadSeedCatalog: %v", err)
	}
	if len(cat.Permissions) < 60 {
		t.Fatalf("expected full canonical permission catalog, got %d", len(cat.Permissions))
	}
	permSet := make(map[string]bool, len(cat.Permissions))
	for _, p := range cat.Permissions {
		if p.ID == "" || p.Code == "" {
			t.Fatalf("invalid seed permission entry: %+v", p)
		}
		if permSet[p.Code] {
			t.Fatalf("duplicate seed permission code: %q", p.Code)
		}
		permSet[p.Code] = true
	}
	for _, role := range cat.Roles {
		for _, code := range role.Permissions {
			if !permSet[code] {
				t.Fatalf("seed role %q references unknown permission %q", role.Name, code)
			}
		}
	}

	ds := datastoretest.NewStore(t, "domains.rbac", Schema())
	writer := &recordingRoleWriter{}
	dir := stubAccountDirectory{
		"acc-1": {AccountID: "acc-1", UID: 1, Email: "root@example.test", Roles: []string{"super_admin"}},
		"acc-2": {AccountID: "acc-2", UID: 2, Email: "ops@example.test", Roles: []string{"user"}},
	}
	r := &RBAC{
		Store:    ds,
		Grants:   writer,
		Accounts: dir,
		AutoSeed: true,
	}

	perms, totalPerms, err := r.ListPermissions(ctx, api.SearchQuery{Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("ListPermissions: %v", err)
	}
	if totalPerms != int64(len(cat.Permissions)) || len(perms) != len(cat.Permissions) {
		t.Fatalf("expected %d seeded permissions, got total=%d len=%d", len(cat.Permissions), totalPerms, len(perms))
	}

	roles, totalRoles, err := r.ListRoles(ctx, api.SearchQuery{Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if totalRoles != int64(len(cat.Roles)) || len(roles) != len(cat.Roles) {
		t.Fatalf("expected %d seeded roles, got total=%d len=%d", len(cat.Roles), totalRoles, len(roles))
	}

	// Assigning protected system role super_admin to another account must succeed without ErrRBACReference.
	if err := r.SetUserRoles(ctx, 2, []string{"super_admin"}, 1000); err != nil {
		t.Fatalf("SetUserRoles(super_admin): %v", err)
	}
	if got := writer.assigned["acc-2"]; len(got) != 1 || got[0] != "super_admin" {
		t.Fatalf("expected super_admin assigned to acc-2, got %+v", got)
	}

	// GetUserRoles for root admin resolves the seeded super_admin role definition.
	ur, err := r.GetUserRoles(ctx, 1)
	if err != nil {
		t.Fatalf("GetUserRoles(1): %v", err)
	}
	if len(ur.Roles) != 1 || ur.Roles[0].Name != "super_admin" || len(ur.Roles[0].Permissions) != len(cat.Permissions) {
		t.Fatalf("unexpected resolved super_admin role: %+v", ur.Roles)
	}

	// Repeated calls remain idempotent.
	_, totalAgain, err := r.ListRoles(ctx, api.SearchQuery{Page: 1, PageSize: 50})
	if err != nil || totalAgain != totalRoles {
		t.Fatalf("expected idempotent role count=%d, got %d err=%v", totalRoles, totalAgain, err)
	}
}
