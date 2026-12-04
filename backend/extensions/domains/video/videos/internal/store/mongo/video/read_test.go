package persistence

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type profileJoins struct{}

func (profileJoins) DetailSource() string { return "profiles" }

func (profileJoins) LookupByUUID(local, alias string) bson.M {
	return bson.M{"$lookup": bson.M{"from": "profiles", "localField": local, "foreignField": "UUID", "as": alias}}
}
func (profileJoins) LookupByUID(local, alias string) bson.M {
	return bson.M{"$lookup": bson.M{"from": "profiles", "localField": local, "foreignField": "uid", "as": alias}}
}
func (p profileJoins) PendingUploaderLookup() bson.M { return p.LookupByUID("uploaderId", "authors") }

type homepageRule struct {
	uid  int64
	hint string
	err  error
}

func (h *homepageRule) HomepageFilter(_ context.Context, uid int64, hint string) (mongo.Pipeline, bson.M, error) {
	h.uid, h.hint = uid, hint
	return nil, bson.M{"isBlockedByOther": bson.M{"$literal": false}}, h.err
}

func TestReadProjectionsUseOriginalJoinOrderAndOptionalFields(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	adapters := mongoadapters.ForDatabase(db)
	rules := &homepageRule{}
	r := Reader{DB: adapters, Docs: adapters, Profiles: profileJoins{}, Blocking: rules}
	profileID := bson.NewObjectID()
	if _, err := db.Collection("profiles").InsertOne(ctx, bson.M{"_id": profileID, "UUID": "author", "uid": int64(7), "username": "name", "privateField": "private"}); err != nil {
		t.Fatal(err)
	}
	tagID := bson.NewObjectID()
	tag := bson.A{bson.M{"_id": tagID, "tagId": 22}}
	data := []bson.M{{"videoId": int64(11), "uploaderUUID": "missing", "uploaderId": int64(9), "pendingReview": false, "title": "orphan", "videoTagList": tag, "uploadDate": int64(3)}, {"videoId": int64(12), "uploaderUUID": "author", "uploaderId": int64(7), "pendingReview": false, "title": "visible", "videoTagList": tag, "uploadDate": int64(2)}, {"videoId": int64(13), "uploaderUUID": "author", "uploaderId": int64(9), "pendingReview": true, "title": "pending", "uploadDate": int64(4)}, {"videoId": int64(14), "uploaderUUID": "author", "uploaderId": int64(7), "pendingReview": false, "title": "second", "uploadDate": int64(1)}}
	for _, video := range data {
		video["editDateTime"] = bson.DateTime(123)
		video["watchedCount"] = int64(9007199254740993)
		video["image"] = nil
		video["videoPart"] = bson.A{bson.M{"_id": bson.NilObjectID, "id": int32(0)}}
	}
	if _, err := db.Collection("videos").InsertMany(ctx, data); err != nil {
		t.Fatal(err)
	}
	if !r.Exists(ctx, 11) || r.Exists(ctx, 13) || r.Exists(ctx, 0) {
		t.Fatal("public presence changed")
	}
	row, err := r.Detail(ctx, 12)
	if err != nil || row["title"] != "visible" || row["uploaderInfo"].(map[string]any)["username"] != "name" || row["uploaderInfo"].(map[string]any)["privateField"] != nil {
		t.Fatal(row, err)
	}
	for _, id := range []int64{11, 13} {
		if _, err := r.Detail(ctx, id); !errors.Is(err, api.ErrNotFound) {
			t.Fatalf("detail %d: %v", id, err)
		}
	}
	home, err := r.Home(ctx, 99, "hint")
	if err != nil || rules.uid != 99 || rules.hint != "hint" || len(home) != 2 || home[0]["title"] != "visible" || home[0]["isBlockedByOther"] != false {
		t.Fatal(home, rules, err)
	}
	failure := errors.New("rules unavailable")
	rules.err = failure
	if _, err := r.Home(ctx, 99, "hint"); !errors.Is(err, failure) {
		t.Fatalf("home rules error %v", err)
	}
	ordered, err := r.ByKeywords(ctx, []int64{14, 13, 11, 12, 14})
	if err != nil || len(ordered) != 2 || ordered[0]["title"] != "second" || ordered[1]["title"] != "visible" || ordered[0]["_id"] != nil {
		t.Fatal(ordered, err)
	}
	rows, err := r.ByTags(ctx, []float64{22})
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	for _, row := range rows {
		if row["id"] == nil || row["videoTagList"].([]any)[0].(map[string]any)["id"] != tagID.Hex() {
			t.Fatal(row)
		}
		if row["title"] == "orphan" && row["uploaderInfo"] != nil {
			t.Fatal(row)
		}
		if row["title"] == "visible" && row["uploaderInfo"].(map[string]any)["id"] != profileID.Hex() {
			t.Fatal(row)
		}
	}
	pending, err := r.PendingVideoList(ctx)
	if err != nil || len(pending) != 1 || pending[0]["title"] != "pending" || pending[0]["id"] == nil || pending[0]["uploaderInfo"] != nil {
		t.Fatal(pending, err)
	}
	authors, err := r.ByAuthor(ctx, 9)
	if err != nil || len(authors) != 1 || authors[0]["title"] != "orphan" {
		t.Fatal(authors, err)
	}
	for _, result := range [][]map[string]any{{row}, home, ordered, rows, pending, authors} {
		for _, video := range result {
			assertNeutralRead(t, video)
			if image, present := video["image"]; !present || image != nil {
				t.Fatalf("stored null image: %#v", video)
			}
			if _, present := video["description"]; present || video["watchedCount"] != int64(9007199254740993) {
				t.Fatalf("missing description or large integer changed: %#v", video)
			}
			if date, ok := video["editDateTime"]; ok && date != time.UnixMilli(123).UTC() {
				t.Fatalf("stored millisecond instant: %#v", date)
			}
			if parts, ok := video["videoPart"]; ok {
				part := parts.([]any)[0].(map[string]any)
				if part["_id"] != bson.NilObjectID.Hex() || part["id"] != int32(0) {
					t.Fatalf("stored zero ObjectID or part number changed: %#v", part)
				}
			}
		}
	}
	if _, err := db.Collection("videos").InsertOne(ctx, data[1]); err != nil {
		t.Fatal(err)
	}
	if r.Exists(ctx, 12) {
		t.Fatal("duplicate public records must fail the exact-one existence check")
	}
}

func TestHomeSelectsFirstHundredBeforeUnwindingMissingAuthorsAndSorting(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 20*time.Second)
	if _, err := db.Collection("profiles").InsertOne(ctx, bson.M{"UUID": "visible"}); err != nil {
		t.Fatal(err)
	}
	var videos []bson.M
	for i := int64(1); i <= 101; i++ {
		author := "visible"
		if i == 100 {
			author = "absent"
		}
		videos = append(videos, bson.M{"videoId": i, "uploaderUUID": author, "pendingReview": false, "uploadDate": i})
	}
	if _, err := db.Collection("videos").InsertMany(ctx, videos); err != nil {
		t.Fatal(err)
	}
	adapters := mongoadapters.ForDatabase(db)
	r := Reader{DB: adapters, Docs: adapters, Profiles: profileJoins{}, Blocking: &homepageRule{}}
	rows, err := r.Home(ctx, 0, "")
	if err != nil || len(rows) != 99 {
		t.Fatalf("got %d homepage rows, %v", len(rows), err)
	}
	for i, row := range rows {
		if want := int64(99 - i); row["videoId"] != want {
			t.Fatalf("row %d: want video %d, got %v", i, want, row["videoId"])
		}
	}
	if err := EnsureIndexes(ctx, db, adapters); err != nil {
		t.Fatal(err)
	}
	after, err := r.Home(ctx, 0, "")
	if err != nil || !reflect.DeepEqual(rows, after) {
		t.Fatal("pending queue index changed the first hundred public candidates")
	}
}
