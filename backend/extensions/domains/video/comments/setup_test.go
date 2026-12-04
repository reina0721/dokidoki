package comments

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type setupCapture struct {
	item dbconn.Preparation
	err  error
}

func (s *setupCapture) AddSetup(v dbconn.Preparation) error { s.item = v; return s.err }
func TestSetupPreservesCompatibilityOrderAndAddsOnlyReadIndexes(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	capture := new(setupCapture)
	if err := RegisterSetup(SetupInputs{Setups: capture}); err != nil || capture.item.ID != "video-comment" || capture.item.Order != 90 || capture.item.Suborder != 0 || capture.item.Ensure == nil {
		t.Fatal(capture, err)
	}
	before, err := db.ListCollectionNames(ctx, bson.D{})
	if err != nil || len(before) != 0 {
		t.Fatal(before, err)
	}
	for range 2 {
		if err = capture.item.Ensure(ctx, dbconn.New(func() *mongo.Database { return db })); err != nil {
			t.Fatal(err)
		}
	}
	for coll, want := range map[string]map[string]bool{
		"video-comments":          {"commentRoute_1": true, "videoId_1_commentIndex_1": false},
		"removed-video-comments":  {"commentRoute_1": true},
		"video-comment-upvotes":   {"commentId_1_UUID_1_invalidFlag_1": false},
		"video-comment-downvotes": {"commentId_1_UUID_1_invalidFlag_1": false},
	} {
		indexes, err := db.Collection(coll).Indexes().ListSpecifications(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, idx := range indexes {
			if idx.Name == "_id_" {
				continue
			}
			u, ok := want[idx.Name]
			if !ok || u != (idx.Unique != nil && *idx.Unique) {
				t.Fatalf("unexpected %s index %+v", coll, idx)
			}
			delete(want, idx.Name)
		}
		if len(want) != 0 {
			t.Fatal("missing indexes", coll, want)
		}
	}
	after, err := db.ListCollectionNames(ctx, bson.D{})
	if err != nil || len(after) != 4 {
		t.Fatal(after, err)
	}
	capture.err = errors.New("closed")
	if err = RegisterSetup(SetupInputs{Setups: capture}); !errors.Is(err, capture.err) {
		t.Fatal(err)
	}
}
