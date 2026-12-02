package store_test

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestAccountProjectionsBoundEachReadToItsDeclaredFields(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	accounts := principals.New(t, mongoadapters.Database{DB: db})
	uid := int64(7)
	collection := accounts.ProfileSourceCollection()
	_, err := db.Collection(collection).InsertOne(ctx, bson.M{
		"UUID": "actor", "uid": uid, "token": "session", "email": nil, "emailLowerCase": "member@example.test",
		"passwordHashHash": "stored", "userDataBootstrapHint": "hint", "roles": bson.A{"blocked"}, "totalCount": 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, row map[string]any, present ...string) {
		t.Helper()
		if len(row) != len(present) {
			t.Fatalf("%s returned %d fields, want %d", name, len(row), len(present))
		}
		for _, key := range present {
			if _, ok := row[key]; !ok {
				t.Fatalf("%s lost field %s", name, key)
			}
		}
	}
	query := func(pipe mongo.Pipeline) map[string]any {
		t.Helper()
		cursor, err := db.Collection(collection).Aggregate(ctx, pipe)
		if err != nil {
			t.Fatal(err)
		}
		defer cursor.Close(ctx)
		var rows []map[string]any
		if err := cursor.All(ctx, &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 {
			t.Fatal("expected one projection row", len(rows))
		}
		return rows[0]
	}
	path, pipe, valid := accounts.RolePathSource(api.Subject{UID: &uid})
	if !valid || path != collection {
		t.Fatal("invalid role path prefix")
	}
	check("permission", query(pipe), "_id", "roles")
	path, pipe, valid = accounts.RoleDetailsSource(uid)
	if !valid || path != collection {
		t.Fatal("invalid role details prefix")
	}
	check("roles", query(pipe), "_id", "roles", "uid", "UUID")
	if _, _, valid = accounts.RolePathSource(api.Subject{UID: &uid, UUID: "actor"}); valid {
		t.Fatal("accepted ambiguous role source")
	}

	self, fields := accounts.SelfProfileSource("actor", "session")
	check("self source", query(self), "_id", "uid", "UUID", "email", "roles", "userDataBootstrapHint")
	selfRow := query(append(self, bson.D{{Key: "$project", Value: fields}}))
	check("self result", selfRow, "_id", "uid", "uuid", "email", "roles", "userDataBootstrapHint")
	if selfRow["email"] != nil || selfRow["uuid"] != "actor" {
		t.Fatal("private profile lost explicit null or UUID alias")
	}
	bootstrap, fields := accounts.BootstrapProfileSource(uid, "hint")
	check("bootstrap", query(append(bootstrap, bson.D{{Key: "$project", Value: fields}})), "_id", "uid", "uuid", "roles", "userDataBootstrapHint")
	for _, blocked := range []bool{false, true} {
		reviews, fields := accounts.ReviewProfileSource(blocked)
		check("review", query(append(reviews, bson.D{{Key: "$project", Value: fields}})), "_id", "uid", "UUID", "email", "roles", "totalCount")
	}
	public, err := accounts.LookupPublicProfile(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	check("public", public, "_id", "UUID", "roles")
}
