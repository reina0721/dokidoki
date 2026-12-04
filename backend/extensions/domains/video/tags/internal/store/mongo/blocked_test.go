package mongo

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

func TestBlockedTagDocumentsKeepFullWireAndUnkeyedMatches(t *testing.T) {
	ctx := t.Context()
	_, db := mongotest.MongoDatabase(t, 0)
	native := mongoadapters.ForDatabase(db)
	reader := BlockDocuments{DB: native, Documents: native}
	if _, err := db.Collection("video-tags").InsertMany(ctx, []bson.D{
		{{Key: "tagId", Value: 12}, {Key: "extra", Value: bson.D{{Key: "zeta", Value: 7}, {Key: "alpha", Value: nil}}}, {Key: "_id", Value: int64(9007199254740993)}},
		{{Key: "tagId", Value: 12}, {Key: "_id", Value: "second"}}, {{Key: "_id", Value: "absent"}}, {{Key: "_id", Value: "null"}, {Key: "tagId", Value: nil}},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := reader.BlockTagDocuments(ctx, []int32{12, 99})
	if err != nil || len(got[12]) != 2 || len(got[99]) != 0 {
		t.Fatal(got, err)
	}
	if string(got[12][0]) != `{"_id":9007199254740993,"extra":{"alpha":null,"zeta":7},"tagId":12}` || string(got[12][1]) != `{"_id":"second","tagId":12}` {
		t.Fatalf("expanded wire %s", got[12])
	}
	missing, err := reader.UnkeyedBlockTagDocuments(ctx)
	if err != nil || len(missing) != 2 || string(missing[0]) != `{"_id":"absent"}` || string(missing[1]) != `{"_id":"null","tagId":null}` {
		t.Fatalf("unkeyed %s (%v)", missing, err)
	}
}
