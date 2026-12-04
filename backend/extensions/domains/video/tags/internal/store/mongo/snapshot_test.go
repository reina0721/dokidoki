package mongo

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestVideoTagSnapshotMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	port := mongoadapters.ForDatabase(db)
	if err := EnsureIndexes(port)(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := catalog.Repository{Raw: Store{DB: port, Tx: port}, Snapshots: catalog.Snapshots{IDs: testIDs(t)}}
	id := bson.NewObjectID()
	names := []api.TagLanguage{{Lang: "zh", TagName: []api.TagName{{ID: id.Hex(), Name: "星", IsDefault: new(false)}}}}
	got, err := store.Create(ctx, names)
	if err != nil || got != 1 {
		t.Fatalf("create returned %d: %v", got, err)
	}
	if names[0].ID != "" {
		t.Fatal("allocated an embedded ID in the caller's input")
	}
	rows, err := store.Search(ctx, "星")
	if err != nil || len(rows) != 1 || rows[0].ID == "" || rows[0].TagNameList[0].ID == "" || rows[0].TagNameList[0].TagName[0].ID != id.Hex() {
		t.Fatalf("stored tag %+v: %v", rows, err)
	}
	if _, err := store.Create(ctx, names); !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("second tag with the same name: %v", err)
	}
	var counter struct {
		Value int64 `bson:"sequenceValue"`
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video-tag"}).Decode(&counter); err != nil || counter.Value != 1 {
		t.Fatalf("duplicate left counter at %d: %v", counter.Value, err)
	}
}

func TestConcurrentTagIDsRecoverFromImportedCollection(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	port := mongoadapters.ForDatabase(db)
	if err := EnsureIndexes(port)(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("video-tags").InsertOne(ctx, bson.M{"tagId": 50, "tagNameList": bson.A{
		bson.M{"lang": "ja", "tagName": bson.A{bson.M{"name": "先", "isDefault": true}}}}}); err != nil {
		t.Fatal(err)
	}
	store := catalog.Repository{Raw: Store{DB: port, Tx: port}, Snapshots: catalog.Snapshots{IDs: testIDs(t)}}
	type result struct {
		id  int64
		err error
	}
	results := make(chan result, 2)
	for _, name := range []string{"parallelA", "parallelB"} {
		go func() {
			id, err := store.Create(ctx, []api.TagLanguage{{Lang: "en", TagName: []api.TagName{{Name: name, IsDefault: new(true)}}}})
			results <- result{id, err}
		}()
	}
	seen := map[int64]bool{}
	for range 2 {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
		}
		seen[r.id] = true
	}
	if !seen[51] || !seen[52] {
		t.Fatalf("after restore got tag IDs %v", seen)
	}
}

func testIDs(t *testing.T) entropy.EmbeddedIDs {
	t.Helper()
	s, e := entropy.NewEmbeddedSequence(nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
