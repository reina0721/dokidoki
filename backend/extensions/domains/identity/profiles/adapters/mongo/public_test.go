package mongo_test

import (
	"testing"

	profiles "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestPublicIdentitiesRecognizeLegacyNumericUID(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	source := mongoadapters.ForDatabase(db)
	out, err := profiles.BindPublic(profiles.ReadInputs{Database: source, Documents: source})
	if err != nil {
		t.Fatal(err)
	}
	var senders api.CommentSender = out.Sender
	var uploaders api.UploaderCheck = out.Uploader
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"uid": float64(71), "UUID": "author", "username": "shown", "internalExample": "hidden"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := uploaders.HasUploader(ctx, "author"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	row, err := senders.CommentSender(ctx, 71)
	if err != nil || row["username"] == nil || row["internalExample"] != nil {
		t.Fatal(row, err)
	}
}
