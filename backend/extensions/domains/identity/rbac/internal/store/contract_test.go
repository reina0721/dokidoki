package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/profileprojection"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"testing"
	"time"
)

func rbacTestDB(t *testing.T) (context.Context, *mongo.Database) {
	t.Helper()
	return mongotest.MongoDatabase(t, 60*time.Second)
}

func repository(t *testing.T, db *mongo.Database) *RBAC {
	t.Helper()
	src := mongoadapters.Database{DB: db}
	acct := principals.New(t, mongoadapters.Database{DB: db})
	return &RBAC{DB: src, Tx: src, Accounts: acct.RoleSource, Grants: acct.Roles, Profiles: profileprojection.New(t, mongoadapters.Database{DB: db})}
}
func TestRBACMongoContract(t *testing.T) {
	ctx, db := rbacTestDB(t)
	// An existing equivalent custom-named index must not get recreated.
	_, err := db.Collection(rbacPaths).Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "apiPath", Value: 1}}, Options: options.Index().SetUnique(true).SetName("existing_api_path")})
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureRBACIndexes(ctx, db, mongoadapters.Adapters()); err != nil {
		t.Fatal(err)
	}
	if err := EnsureRBACIndexes(ctx, db, mongoadapters.Adapters()); err != nil {
		t.Fatal(err)
	}
	r := repository(t, db)
	if _, err = r.CreatePath(ctx, RBACPath{UUID: "path-id", Path: "/edit"}); err != nil {
		t.Fatal(err)
	}
	if _, err = r.CreatePath(ctx, RBACPath{UUID: "different", Path: "/edit"}); !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("duplicate path: %v", err)
	}
	if _, err = r.CreateRole(ctx, RBACRole{UUID: "role-id", Name: "editor", Permissions: []string{}}); err != nil {
		t.Fatal(err)
	}
	if _, err = r.SetPermissions(ctx, "editor", "admin", []string{"/missing"}, 1); !errors.Is(err, ErrRBACReference) {
		t.Fatalf("missing permission: %v", err)
	}
	if _, err = r.SetPermissions(ctx, "not-a-role", "admin", []string{"/edit"}, 1); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("implicit upsert: %v", err)
	}
	if _, err = r.SetPermissions(ctx, "editor", "admin", []string{"/edit"}, 2); err != nil {
		t.Fatal(err)
	}
	if err = r.DeletePath(ctx, "/edit"); !errors.Is(err, ErrRBACAssigned) {
		t.Fatalf("assigned path: %v", err)
	}
	q := RBACSearch{Page: 1, PageSize: 2}
	q.Path.Path = "EDI"
	paths, count, err := r.ListPaths(ctx, q)
	if err != nil || count != 1 || len(paths) != 1 || paths[0].IsAssignedOnce == nil || !*paths[0].IsAssignedOnce {
		t.Fatal(paths, count, err)
	}
	roles, count, err := r.ListRoles(ctx, q)
	if err != nil || count != 1 || len(roles) != 1 || roles[0].Paths == nil || len(*roles[0].Paths) != 1 || (*roles[0].Paths)[0].Path != "/edit" {
		t.Fatal(roles, count, err)
	}
	q.Page = 2
	if paths, count, err = r.ListPaths(ctx, q); err != nil || count != 1 || paths == nil || len(paths) != 0 {
		t.Fatal(paths, count, err)
	}
	q.Path.Path = "unmatched"
	if _, _, err = r.ListPaths(ctx, q); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("zero match: %v", err)
	}
	// Older documents store temporal values and UIDs as BSON doubles.
	if _, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "target", "uid": float64(25), "editDateTime": float64(2), "roles": bson.A{}}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "target", "uid": float64(25), "username": "user"}); err != nil {
		t.Fatal(err)
	}
	id := int64(25)
	if err = r.SetUserRoles(ctx, Subject{UID: &id}, []string{"missing"}, 4); !errors.Is(err, ErrRBACReference) {
		t.Fatal(err)
	}
	if err = r.SetUserRoles(ctx, Subject{UID: &id}, []string{"editor"}, 4); err != nil {
		t.Fatal(err)
	}
	u, err := r.UserRoles(ctx, 25)
	if err != nil || u.UUID != "target" || u.Username == nil || *u.Username != "user" || len(u.Roles) != 1 || u.Roles[0].Name != "editor" {
		t.Fatal(u, err)
	}
	otherUID := int64(77)
	if err = r.SetUserRoles(ctx, Subject{UUID: "target", UID: &otherUID}, []string{"editor"}, 5); err != nil {
		t.Fatal("UUID precedence", err)
	}
	if err = r.SetUserRoles(ctx, Subject{UID: &otherUID}, []string{}, 5); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal("missing user upsert", err)
	}
	if _, err = r.SetPermissions(ctx, "editor", "admin", []string{}, 5); err != nil {
		t.Fatal(err)
	}
	if err = r.DeletePath(ctx, "/edit"); err != nil {
		t.Fatal(err)
	}
	if err = r.DeleteRole(ctx, "editor"); err != nil {
		t.Fatal(err)
	}
	u, err = r.UserRoles(ctx, 25)
	if err != nil || u.Roles == nil || len(u.Roles) != 0 {
		t.Fatal(u, err)
	}
}
