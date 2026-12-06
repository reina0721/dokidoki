package store

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestProfileSeedUsesTheRegistrationTransaction(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	seed := Registration{Database: mongoadapters.ForDatabase(db).Connection()}
	if err := seed.Seed(ctx, "outside", 1, "outside", nil, 100); err == nil {
		t.Fatal("accepted a profile write outside registration")
	}
	profiles, settings := db.Collection("user-infos"), db.Collection("user-settings")
	if _, err := settings.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "uid", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.InsertOne(ctx, bson.M{"uid": int64(2), "UUID": "reserved"}); err != nil {
		t.Fatal(err)
	}
	session, err := db.Client().StartSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.EndSession(ctx)
	within := func(uuid string, uid int64, name string, nick *string) error {
		_, err := session.WithTransaction(ctx, func(tx context.Context) (any, error) { return nil, seed.Seed(tx, uuid, uid, name, nick, 101) })
		return err
	}
	if err := within("rolled-back", 2, "taken", nil); !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("settings did not reject its conflicting uid: %v", err)
	}
	if n, err := profiles.CountDocuments(ctx, bson.D{}); err != nil || n != 0 {
		t.Fatalf("profile leaked after failed settings write: %d, %v", n, err)
	}
	name := "\uFEFFe\u0301\u00a0"
	if got := seed.NormalizeUsername(name); got != "é" {
		t.Fatalf("got %q", got)
	}
	nick := ""
	if err := within("committed", 3, "é", &nick); err != nil {
		t.Fatal(err)
	}
	if err := within("absent-nick", 4, "second", nil); err != nil {
		t.Fatal(err)
	}
	var profile, setting bson.M
	if err := profiles.FindOne(ctx, bson.M{"UUID": "committed"}).Decode(&profile); err != nil {
		t.Fatal(err)
	}
	if err := settings.FindOne(ctx, bson.M{"UUID": "committed"}).Decode(&setting); err != nil {
		t.Fatal(err)
	}
	if profile["userNickname"] != "" || profile["isUpdatedAfterReview"] != true || profile["username"] != "é" || profile["usernameLowerCase"] != "é" || profile["editDateTime"] != int64(101) || setting["createDateTime"] != int64(101) {
		t.Fatal(profile, setting)
	}
	if setting["locale"] != "en" || setting["timezone"] != "UTC" || setting["unitSystem"] != "metric" || setting["themeType"] != "system" {
		t.Fatal("unexpected default settings:", setting)
	}
	priv, ok := setting["privacy"].(bson.D)
	if !ok || len(priv) != 0 {
		t.Fatal("expected empty privacy document:", setting)
	}
	row, err := profiles.FindOne(ctx, bson.M{"UUID": "absent-nick"}).Raw()
	if err != nil || row.Lookup("userNickname").Type != 0 {
		t.Fatal("absent nickname materialized", err)
	}
}
