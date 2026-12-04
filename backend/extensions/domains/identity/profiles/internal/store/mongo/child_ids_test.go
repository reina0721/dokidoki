package store

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

func TestStoredChildIDsPreserveProvidedGenerateAndAdminOmission(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	source := mongoadapters.ForDatabase(db)
	p := &Profiles{Database: source, Adapter: source}
	const hex = "ABCDEF0123456789ABCDEF01"
	explicit, err := bson.ObjectIDFromHex(hex)
	if err != nil {
		t.Fatal(err)
	}
	child := []map[string]any{{"id": 1}, {"id": 2, "_id": hex}}
	patch := map[string]any{"label": child}
	check := func(collection string, generate bool) {
		t.Helper()
		raw, err := db.Collection(collection).FindOne(ctx, bson.M{"uid": 7}).Raw()
		if err != nil {
			t.Fatal(err)
		}
		list := raw.Lookup("label").Array()
		first := list.Index(0).Document()
		second := list.Index(1).Document()
		if id, ok := first.Lookup("_id").ObjectIDOK(); ok != generate || (ok && id.IsZero()) {
			t.Fatalf("%s missing child ID policy: %v %v", collection, id, ok)
		}
		if id, ok := second.Lookup("_id").ObjectIDOK(); !ok || id != explicit {
			t.Fatalf("%s provided ID changed: %v %v", collection, id, ok)
		}
		if child[0]["_id"] != nil || child[1]["_id"] != hex {
			t.Fatal("storage mutated caller input")
		}
	}
	if row, err := p.SaveUpdatedProfile(ctx, "r", 7, patch); err != nil || row["_publicDetailRevision"] != nil {
		t.Fatal(err)
	}
	check("user-infos", true)
	if _, err := p.SaveProfile(ctx, "r", 7, patch); err != nil {
		t.Fatal(err)
	}
	check("user-infos", false)
	raw, err := db.Collection("user-infos").FindOne(ctx, bson.M{"uid": 7}).Raw()
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := raw.Lookup("_publicDetailRevision").Int64OK(); !ok || n != 2 {
		t.Fatalf("profile revision = %d, %v", n, ok)
	}

	if err := p.SaveSettings(ctx, "r", 7, patch); err != nil {
		t.Fatal(err)
	}
	check("user-settings", true)
}
