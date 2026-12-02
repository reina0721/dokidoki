package api_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSnapshotPreservesSubmittedNamesAndIDs(t *testing.T) {
	_, snapshots, err := tags.RegisterProjections()
	if err != nil {
		t.Fatal(err)
	}
	legacyID := bson.NewObjectID().Hex()
	original := api.TagSnapshot{
		TagID: 41, EditDateTime: 87,
		TagNameList: []api.TagLanguage{{ID: legacyID, Lang: "ja", TagName: []api.TagName{
			{Name: "名", IsDefault: new(false)},
		}}},
	}
	got := snapshots.Snapshot(original)
	if got.TagID != 41 || got.EditDateTime != 87 || got.TagNameList[0].ID != legacyID || got.TagNameList[0].Lang != "ja" {
		t.Fatalf("legacy snapshot changed: %+v", got)
	}
	name := got.TagNameList[0].TagName[0]
	if name.Name != "名" || name.IsDefault == nil || *name.IsDefault || name.IsOriginalTagName != nil {
		t.Fatalf("name flags changed: %+v", name)
	}
	for _, id := range []string{got.ID, name.ID} {
		if _, err := bson.ObjectIDFromHex(id); err != nil {
			t.Fatalf("missing generated identifier: %v", err)
		}
	}
	if got.ID == name.ID {
		t.Fatal("snapshot levels share a generated ID")
	}
	*name.IsDefault = true
	got.TagNameList[0].TagName[0].Name = "changed"
	if original.ID != "" || original.TagNameList[0].TagName[0].ID != "" || original.TagNameList[0].TagName[0].Name != "名" || *original.TagNameList[0].TagName[0].IsDefault {
		t.Fatal("snapshot modified the submission")
	}
}
