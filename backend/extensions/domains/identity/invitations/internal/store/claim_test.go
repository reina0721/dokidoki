package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type nativeDB struct{ db *mongo.Database }

func (n nativeDB) Database() *mongo.Database { return n.db }

func TestInvitationProfileJoinOnlyExposesCodeAndPreservesMissingRow(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	s := Store{Database: nativeDB{db}}
	profiles := db.Collection("fixture-profiles")
	if _, err := profiles.InsertMany(ctx, []bson.M{{"UUID": "assignee"}, {"UUID": "missing"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection(invitations).InsertOne(ctx, bson.M{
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

func TestClaimUsesCallerTransactionAndRefusesDisallowedRows(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	s := Store{Database: nativeDB{db}}
	for _, record := range []bson.M{{"invitationCode": "KIRA-0000-0001", "disabled": true}, {"invitationCode": "KIRA-0000-0002", "disabled": false, "assignee": int64(5)}} {
		if _, err := db.Collection(invitations).InsertOne(ctx, record); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := s.Claim(ctx, "KIRA-0000-0001", 3, "actor", 1); err == nil || ok {
		t.Fatal("accepted detached invitation mutation")
	}
	session, err := db.Client().StartSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(tx context.Context) (any, error) {
		for _, code := range []string{"KIRA-0000-0001", "KIRA-0000-0002", "KIRA-0000-9999"} {
			ok, err := s.Claim(tx, code, 3, "actor", 1)
			if err != nil {
				return nil, err
			}
			if ok {
				t.Fatal("claimed disabled, already assigned, or missing invitation")
			}
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
