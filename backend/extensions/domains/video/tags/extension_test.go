package tags

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBlockListJoinUsesStoredTagID(t *testing.T) {
	read, _, err := RegisterProjections()
	if err != nil {
		t.Fatal(err)
	}
	want := bson.M{"$lookup": bson.M{"from": "video-tags", "localField": "tagIdInt", "foreignField": "tagId", "as": "item"}}
	first := read.BlockTagLookup()
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("block list projection %+v", first)
	}
	delete(first, "$lookup")
	if !reflect.DeepEqual(read.BlockTagLookup(), want) {
		t.Fatal("mutating one request changed the next projection")
	}
}
