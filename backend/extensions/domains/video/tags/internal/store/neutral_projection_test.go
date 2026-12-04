package store

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Walk concrete values, including values hidden behind any in a nested map.
// The inputs are finite projections returned by the repository.
func nativeProjectionValue(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	if strings.HasPrefix(v.Type().PkgPath(), "go.mongodb.org/mongo-driver/") {
		return true
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		return !v.IsNil() && nativeProjectionValue(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			if nativeProjectionValue(v.Field(i)) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			if nativeProjectionValue(v.Index(i)) {
				return true
			}
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			if nativeProjectionValue(it.Key()) || nativeProjectionValue(it.Value()) {
				return true
			}
		}
	}
	return false
}

func TestRepositoryReturnsNeutralTagProjection(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	doc, lang, name := bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID()
	if !nativeProjectionValue(reflect.ValueOf(map[string]any{"layers": []any{map[string]any{"id": name}}})) {
		t.Fatal("nested native ID escaped the check")
	}
	if _, err := db.Collection("video-tags").InsertOne(ctx, bson.M{"_id": doc, "tagId": int64(42),
		"tagNameList": bson.A{bson.M{"_id": lang, "lang": "en", "tagName": bson.A{bson.M{"_id": name, "name": "$match", "isDefault": false}}}}}); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: mongoadapters.ForDatabase(db).Connection()}
	rows, err := store.ByIDs(ctx, []float64{42})
	if err != nil {
		t.Fatal(err)
	}
	want := []api.TagSnapshot{{ID: doc.Hex(), TagID: 42, TagNameList: []api.TagLanguage{{ID: lang.Hex(), Lang: "en", TagName: []api.TagName{{ID: name.Hex(), Name: "$match", IsDefault: new(false)}}}}}}
	if nativeProjectionValue(reflect.ValueOf(rows)) || !reflect.DeepEqual(rows, want) {
		t.Fatalf("tag repository returned %+v; want %+v", rows, want)
	}
}
