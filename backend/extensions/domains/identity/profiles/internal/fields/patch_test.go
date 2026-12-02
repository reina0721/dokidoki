package fields

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestProfilePatchWhitelistsNestedValuesAndAssignsIDsOnlyForStorage(t *testing.T) {
	label := map[string]any{"id": "1.5", "labelName": "one", "extra": "omit"}
	patch, ok := PrepareProfile(map[string]any{"avatar": nil, "uid": 99, "label": []any{label}}, false)
	if !ok {
		t.Fatal(patch)
	}
	if avatar, present := patch["avatar"]; !present || avatar != nil {
		t.Fatal("explicit null lost", patch)
	}
	if _, present := patch["uid"]; present {
		t.Fatal("immutable UID accepted")
	}
	item := patch["label"].([]map[string]any)[0]
	if len(item) != 2 || item["id"] != float64(1.5) || item["labelName"] != "one" {
		t.Fatal(item)
	}
	stored := WithIDs(patch)["label"].([]map[string]any)[0]
	if _, ok := stored["_id"].(bson.ObjectID); !ok || item["_id"] != nil || label["_id"] != nil {
		t.Fatal(stored, item, label)
	}
	if _, ok := PrepareProfile(map[string]any{"label": []any{map[string]any{"id": "NaN"}}}, false); ok {
		t.Fatal("NaN label id accepted")
	}
	admin, ok := PrepareProfile(map[string]any{"isUpdatedAfterReview": "false", "userProfileMarkdown": "discard"}, true)
	if !ok || len(admin) != 1 || admin["isUpdatedAfterReview"] != false {
		t.Fatal(admin)
	}
}
