package store

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"

	"testing"
)

func TestInvitationProfileJoinOnlyExposesCodeAndPreservesMissingRow(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	adapter := mongoadapters.ForDatabase(db)
	const view = "fixture_invitation_codes_v1"
	if err := adapter.EnsureReadProjection(ctx, db, view, "user-invitation-codes", "assigneeUUID", "invitationCode"); err != nil {
		t.Fatal(err)
	}
	profiles := db.Collection("fixture-profiles")
	if _, err := profiles.InsertMany(ctx, []bson.M{{"UUID": "assignee"}, {"UUID": "missing"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("user-invitation-codes").InsertOne(ctx, bson.M{
		"assigneeUUID": "assignee", "invitationCode": "KIRA-C001-D002", "creatorUUID": "issuer", "disabled": false,
	}); err != nil {
		t.Fatal(err)
	}
	cursor, err := profiles.Aggregate(ctx, invitationRows(view))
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
