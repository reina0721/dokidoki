package store

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestProfileSeedRollsBackOnSettingsConflictAndPersistsDefaults(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.profiles", Schema())
	seed := Registration{Store: ds}
	profilesCol, settingsCol := ds.Collection("user-infos"), ds.Collection("user-settings")

	if err := settingsCol.InsertOne(ctx, datastore.Document{"uid": int64(2), "UUID": "reserved"}); err != nil {
		t.Fatal(err)
	}
	if err := seed.Seed(ctx, "rolled-back", 2, "taken", nil, 101); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("settings did not reject its conflicting uid: %v", err)
	}
	if n, err := profilesCol.Count(ctx, datastore.All()); err != nil || n != 0 {
		t.Fatalf("profile leaked after failed settings write: %d, %v", n, err)
	}
	name := "\uFEFFe\u0301\u00a0"
	if got := seed.NormalizeUsername(name); got != "é" {
		t.Fatalf("got %q", got)
	}
	nick := ""
	if err := seed.Seed(ctx, "committed", 3, "é", &nick, 101); err != nil {
		t.Fatal(err)
	}
	if err := seed.Seed(ctx, "absent-nick", 4, "second", nil, 101); err != nil {
		t.Fatal(err)
	}
	var profileDocMap, settingDocMap datastore.Document
	if err := profilesCol.FindOne(ctx, datastore.Eq("UUID", "committed"), datastore.FindOneOptions{}, &profileDocMap); err != nil {
		t.Fatal(err)
	}
	if err := settingsCol.FindOne(ctx, datastore.Eq("UUID", "committed"), datastore.FindOneOptions{}, &settingDocMap); err != nil {
		t.Fatal(err)
	}
	if profileDocMap["userNickname"] != "" || profileDocMap["isUpdatedAfterReview"] != true || profileDocMap["username"] != "é" || profileDocMap["usernameLowerCase"] != "é" || profileDocMap["editDateTime"] != int64(101) || settingDocMap["createDateTime"] != int64(101) {
		t.Fatal(profileDocMap, settingDocMap)
	}
	if settingDocMap["locale"] != "en" || settingDocMap["timezone"] != "UTC" || settingDocMap["unitSystem"] != "metric" || settingDocMap["themeType"] != "system" {
		t.Fatal("unexpected default settings:", settingDocMap)
	}
	priv, ok := settingDocMap["privacy"].(map[string]any)
	if !ok || len(priv) != 0 {
		t.Fatal("expected empty privacy document:", settingDocMap)
	}
	var absentDoc datastore.Document
	if err := profilesCol.FindOne(ctx, datastore.Eq("UUID", "absent-nick"), datastore.FindOneOptions{}, &absentDoc); err != nil {
		t.Fatal(err)
	}
	if _, present := absentDoc["userNickname"]; present {
		t.Fatal("absent nickname materialized:", absentDoc)
	}
}
