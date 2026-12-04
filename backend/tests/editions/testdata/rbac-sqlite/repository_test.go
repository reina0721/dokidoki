package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	adapter "github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/adapters/sqlite"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	sqlitehost "github.com/reina0721/dokidoki/backend/extensions/system/sqlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type units []host.Unit

func (u *units) Add(v host.Unit) error { *u = append(*u, v); return nil }

type readModels struct{}

func (readModels) RoleMembershipSourceV1() string { return "member_projection" }
func (readModels) RoleIdentitySourceV1() string   { return "profile_projection" }

type inspection struct{ maintenance.Inspection }

func (i *inspection) AddInspection(rule maintenance.Inspection) error {
	i.Inspection = rule
	return nil
}
func TestSQLiteRoleRelationsProjectionAndConcurrentDeletion(t *testing.T) {
	ctx := t.Context()
	setup := sqlitehost.NewSetups()
	if err := adapter.RegisterSetup(setup); err != nil {
		t.Fatal(err)
	}
	var u units
	bound, err := sqlitehost.Bind(sqlitehost.Inputs{Units: &u, Settings: sqlitehost.Settings{Path: filepath.Join(t.TempDir(), "roles.db"), Mode: "writer"}, Setups: setup})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: u}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	r, err := bound.Database.Runner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE VIEW member_projection AS SELECT 9 AS uid,'subject' AS uuid,'9007199254740993' AS wire_id,'["Named","unknown","Named"]' AS roles_json`,
		`CREATE VIEW profile_projection AS SELECT 'subject' AS uuid,'member' AS username,NULL AS nickname,NULL AS avatar`,
	} {
		if _, err := r.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := adapter.BindRepository(adapter.RepositoryInputs{Database: bound.Database, Transactions: bound.Transactor, Boundary: bound.Boundary, Accounts: readModels{}, Profiles: readModels{}})
	if err != nil {
		t.Fatal(err)
	}
	decision, err := adapter.OpenPath(adapter.PermissionInputs{Database: bound.Database, Accounts: readModels{}})
	if err != nil {
		t.Fatal(err)
	}
	tag := "BeTA"
	for _, key := range []string{"/One", "/Two"} {
		p, err := repo.CreatePath(ctx, api.RBACPath{UUID: "id" + key, Path: key, Type: &tag})
		if err != nil || p.ID != nil || p.Version != nil {
			t.Fatal(p, err)
		}
	}
	zero := 0
	role, err := repo.CreateRole(ctx, api.RBACRole{UUID: "r", Name: "Named", Version: &zero, Permissions: []string{}})
	if err != nil || len(role.ID) != 26 {
		t.Fatal(role, err)
	}
	if _, err := repo.CreateRole(ctx, api.RBACRole{UUID: "r2", Name: "Named"}); err == nil {
		t.Fatal("duplicate name")
	}
	if _, err := repo.CreatePath(ctx, api.RBACPath{UUID: "id/One", Path: "another"}); err == nil {
		t.Fatal("duplicate path UUID")
	}
	role, err = repo.SetPermissions(ctx, "Named", "editor", []string{"/Two", "/One"}, 4)
	if err != nil || role.Edited != 4 || role.Permissions[0] != "/Two" {
		t.Fatal(role, err)
	}
	if _, err := repo.SetPermissions(ctx, "Named", "other", []string{"/Missing"}, 5); !errors.Is(err, api.ErrRBACReference) {
		t.Fatal(err)
	}
	if _, err := repo.RemovePath(ctx, "/Two"); !errors.Is(err, api.ErrRBACAssigned) {
		t.Fatal(err)
	}
	uid := int64(9)
	for _, c := range []struct {
		s    api.Subject
		p    string
		want bool
	}{
		{api.Subject{UID: &uid}, "/Two", true}, {api.Subject{UUID: "subject"}, "/One", true}, {api.Subject{UUID: "subject"}, "/one", false}, {api.Subject{UUID: "SUBJECT"}, "/One", false},
		{api.Subject{UID: &uid, UUID: "subject"}, "/One", false}, {api.Subject{}, "/One", false},
	} {
		ok, err := decision.LookupPath(ctx, c.s, c.p)
		if err != nil || ok != c.want {
			t.Fatal(c, ok, err)
		}
	}
	user, err := repo.UserRoles(ctx, uid)
	if err != nil || string(user.ID) != "9007199254740993" || len(user.Roles) != 1 || user.Username == nil || user.Avatar != nil || user.Roles[0].Paths != nil {
		t.Fatal(user, err)
	}
	q := api.RBACSearch{Page: 1, PageSize: 1}
	pattern := "^be(?=ta)"
	q.Path.Type = &pattern
	p, n, err := repo.ListPaths(ctx, q)
	if err != nil || n != 2 || len(p) != 1 || p[0].Version == nil || p[0].IsAssignedOnce == nil || !*p[0].IsAssignedOnce {
		t.Fatal(p, n, err)
	}
	q.Page = 3
	p, n, err = repo.ListPaths(ctx, q)
	if err != nil || n != 2 || p == nil || len(p) != 0 {
		t.Fatal(p, n, err)
	}
	q.Page = 1
	roles, n, err := repo.ListRoles(ctx, q)
	if err != nil || n != 1 || roles[0].Paths == nil || len(*roles[0].Paths) != 2 || (*roles[0].Paths)[0].Path != "/One" || roles[0].Permissions[0] != "/Two" {
		t.Fatal(roles, n, err)
	}
	q.Role.Name = "missing"
	if _, _, err := repo.ListRoles(ctx, q); !errors.Is(err, api.ErrAbsent) {
		t.Fatal(err)
	}
	var inspected inspection
	if err := adapter.RegisterIndexInspections(adapter.InspectionInputs{Reader: bound.Database, Out: &inspected}); err != nil {
		t.Fatal(err)
	}
	findings, err := inspected.Inspect(ctx)
	if err != nil || len(findings) != 4 {
		t.Fatal(findings, err)
	}
	for _, f := range findings {
		if f.Count != 1 {
			t.Fatal(f)
		}
	}
	if _, err := repo.SetPermissions(ctx, "Named", "actor", []string{}, 6); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	del := make(chan error, 1)
	set := make(chan error, 1)
	go func() { <-start; _, err := repo.RemovePath(ctx, "/One"); del <- err }()
	go func() { <-start; _, err := repo.SetPermissions(ctx, "Named", "actor", []string{"/One"}, 7); set <- err }()
	close(start)
	removed, granted := <-del, <-set
	if !(removed == nil && errors.Is(granted, api.ErrRBACReference) || granted == nil && errors.Is(removed, api.ErrRBACAssigned)) {
		t.Fatalf("delete=%v grant=%v", removed, granted)
	}
	for _, expected := range []api.Deletion{api.DeletionMatched, api.DeletionUnchanged} {
		if outcome, err := repo.RemoveRole(ctx, "Named"); err != nil || outcome != expected {
			t.Fatal(outcome, err)
		}
	}
	if ok, err := decision.LookupPath(ctx, api.Subject{UID: &uid}, "/One"); err != nil || ok {
		t.Fatal("revoked", ok, err)
	}
	user, err = repo.UserRoles(ctx, uid)
	if err != nil || user.Roles == nil || len(user.Roles) != 0 {
		t.Fatal(user, err)
	}
}
