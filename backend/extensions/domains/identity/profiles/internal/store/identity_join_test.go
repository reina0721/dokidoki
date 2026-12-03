package store

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

func TestAccountProjectionsBoundEachReadToItsDeclaredFields(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	adapter := mongoadapters.ForDatabase(db)
	reader := NewProfileReads(&Profiles{Database: adapter, Adapter: adapter})
	accounts := reader.AuthFields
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

func TestInvitationProfileJoinOnlyExposesCodeAndPreservesMissingRow(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	s := sources{}
	profiles := db.Collection("fixture-profiles")
	if _, err := profiles.InsertMany(ctx, []bson.M{{"UUID": "assignee"}, {"UUID": "missing"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("user-invitation-codes").InsertOne(ctx, bson.M{
		"assigneeUUID": "assignee", "invitationCode": "KIRA-C001-D002", "creatorUUID": "issuer", "disabled": false,
	}); err != nil {
		t.Fatal(err)
	}
	cursor, err := profiles.Aggregate(ctx, s.InvitationProfileProjection())
	if err != nil {
		t.Fatal(err)
	}
	defer cursor.Close(ctx)
	var rows []struct {
		UUID       string `bson:"UUID"`
		Invitation bson.M `bson:"invitation"`
	}
	if err := cursor.All(ctx, &rows); err != nil || len(rows) != 2 {
		t.Fatal("left join changed cardinality", err, len(rows))
	}
	for _, row := range rows {
		if row.UUID == "assignee" && (len(row.Invitation) != 1 || row.Invitation["invitationCode"] != "KIRA-C001-D002") {
			t.Fatal("wrong invited profile projection")
		}
		if row.UUID == "missing" && row.Invitation != nil {
			t.Fatal("missing invitation changed to a populated row")
		}
	}
}
