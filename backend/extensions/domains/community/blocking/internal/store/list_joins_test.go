package store

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	"reflect"
	"testing"
)

func TestBlockListJoinUsesStoredTagID(t *testing.T) {
	want := bson.M{"$lookup": bson.M{"from": "video-tags", "localField": "tagIdInt", "foreignField": "tagId", "as": "item"}}
	first := (ListJoins{}).BlockTagLookup()
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("block list projection %+v", first)
	}
	delete(first, "$lookup")
	if !reflect.DeepEqual((ListJoins{}).BlockTagLookup(), want) {
		t.Fatal("mutating one request changed the next projection")
	}
}
