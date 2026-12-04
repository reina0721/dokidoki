package store

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

func TestAccountProjectionsBoundEachReadToItsDeclaredFields(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	native := mongoadapters.ForDatabase(db)
	accounts := New(native, native)
	uid := int64(7)
	_, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"_id": bson.D{{Key: "legacy", Value: int64(9007199254740993)}}, "UUID": "actor", "uid": uid, "token": "session", "email": nil, "emailLowerCase": "member@example.test", "passwordHashHash": "stored", "userDataBootstrapHint": "hint", "roles": bson.A{"blocked"}, "totalCount": 3})
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, row map[string]json.RawMessage, fields ...string) {
		t.Helper()
		if len(row) != len(fields) {
			t.Fatalf("%s returned %d fields, want %d", name, len(row), len(fields))
		}
		for _, k := range fields {
			if _, ok := row[k]; !ok {
				t.Fatalf("%s missing %s", name, k)
			}
		}
	}
	self, err := accounts.SelfProfileFacts(ctx, "actor", "session")
	if err != nil || len(self) != 1 {
		t.Fatal(self, err)
	}
	check("self", self[0], "_id", "uid", "uuid", "email", "roles", "userDataBootstrapHint")
	if string(self[0]["email"]) != "null" || string(self[0]["uuid"]) != `"actor"` || string(self[0]["_id"]) != `{"legacy":9007199254740993}` {
		t.Fatal("private value lost precision, alias or explicit null", self)
	}
	pub, found, err := accounts.PublicProfileFacts(ctx, uid)
	if err != nil || !found {
		t.Fatal(pub, err)
	}
	check("public", pub, "_id", "UUID", "roles")
	bootstrap, err := accounts.BootstrapProfileFacts(ctx, uid, "hint")
	if err != nil || len(bootstrap) != 1 {
		t.Fatal(bootstrap, err)
	}
	check("bootstrap", bootstrap[0], "_id", "uid", "uuid", "roles", "userDataBootstrapHint")
	if err := EnsureExports(ctx, db, native); err != nil {
		t.Fatal(err)
	}
	for _, where := range []bson.M{{}, {"roles": "blocked"}} {
		var row bson.M
		if err := db.Collection(accounts.ReviewProfileSourceV1()).FindOne(ctx, where).Decode(&row); err != nil {
			t.Fatal(err)
		}
		var projected = map[string]json.RawMessage{}
		for k := range row {
			projected[k] = nil
		}
		check("review", projected, "_id", "uid", "UUID", "email", "roles", "totalCount")
	}
}
