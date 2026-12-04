package store

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestProfileLinksKeepMissingNullAndMultipleRows(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	records := []bson.M{
		{"assigneeUUID": "a", "other": "hidden"},
		{"assigneeUUID": "a", "invitationCode": nil},
		{"assigneeUUID": "b", "invitationCode": bson.A{"one", "two"}},
		{"assigneeUUID": "other", "invitationCode": "excluded"},
	}
	if _, err := db.Collection(invitations).InsertMany(ctx, records); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateView(ctx, ProfileSource, invitations, mongo.Pipeline{{{Key: "$project", Value: bson.D{{Key: "_id", Value: 0}, {Key: "assigneeUUID", Value: 1}, {Key: "invitationCode", Value: 1}}}}}); err != nil {
		t.Fatal(err)
	}
	s := Store{Database: nativeDB{db}}
	got, err := s.ProfileInvitationCodes(ctx, []string{"a", "b", "a", "missing"})
	want := map[string][]json.RawMessage{"a": {nil, json.RawMessage("null")}, "b": {json.RawMessage(`["one","two"]`)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("profile invitation links = %s, want %s, err %v", got, want, err)
	}
}
