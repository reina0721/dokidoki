package store

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestRoleDetailsResolveBothOwnersInOneRead(t *testing.T) {
	ctx, db := rbacTestDB(t)
	store := Management{RBAC: repository(t, db)}
	const uid = int64(1<<53 - 1)
	const id = int64(1<<53 + 1)
	insert := func(name string, row bson.M) {
		if _, err := db.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	insert("user-auths", bson.M{"_id": id, "uid": uid, "UUID": "reader", "roles": bson.A{"member", "unknown"}, "token": "private"})
	insert("rbac-roles", bson.M{"_id": "old-id", "roleName": "member", "apiPathPermissions": bson.A{}})
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 2}}).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UserRoles(ctx, uid); !errors.Is(err, api.ErrAbsent) || !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal("missing profile", err)
	}
	insert("user-infos", bson.M{"UUID": "reader", "username": "first", "private": "excluded"})
	insert("user-infos", bson.M{"UUID": "reader", "username": "another"})
	result, err := store.UserRoles(ctx, uid)
	if err != nil || string(result.ID) != "9007199254740993" || result.Username == nil || (*result.Username != "first" && *result.Username != "another") || len(result.Roles) != 1 || string(result.Roles[0].ID) != `"old-id"` || result.Roles[0].Permissions == nil {
		t.Fatalf("legacy role facts: %+v %v", result, err)
	}
	var profile struct {
		Command struct {
			Pipeline  []bson.M
			Collation struct{ Locale string }
		}
	}
	records := db.Collection("system.profile")
	native := bson.M{"command.aggregate": "account_rbac_members_v1", "command.pipeline.0.$match.uid": uid}
	if n, err := records.CountDocuments(ctx, native); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if err := records.FindOne(ctx, native).Decode(&profile); err != nil {
		t.Fatal(err)
	}
	if p := profile.Command.Pipeline; len(p) != 7 || profile.Command.Collation.Locale != "simple" {
		t.Fatal(profile.Command)
	} else {
		projected, ok := p[1]["$project"].(bson.D)
		if !ok {
			t.Fatal(p[1])
		}
		if len(projected) != 3 || projected[0].Key != "UUID" || projected[1].Key != "uid" || projected[2].Key != "roles" {
			t.Fatal(projected)
		}
	}
	if _, err := store.UserRoles(ctx, uid+1); !errors.Is(err, api.ErrAbsent) {
		t.Fatal("out-of-range UID", err)
	}
	if n, err := records.CountDocuments(ctx, bson.M{"command.aggregate": "account_rbac_members_v1"}); n != 2 || err != nil {
		t.Fatal("invalid UID reached storage", n, err)
	}
}
