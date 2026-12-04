package store

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type pageMeter struct {
	telemetry.Observer
	outcomes []string
}

func (m *pageMeter) Record(_ context.Context, s telemetry.Sample) {
	if s.Signal != "input.work" || s.Operation != "page" {
		panic("unexpected dimension")
	}
	m.outcomes = append(m.outcomes, s.Outcome)
}

type filter struct{ err error }

func (f filter) CommentFilter(_ context.Context, actor, token string) (mongo.Pipeline, bson.M, error) {
	if actor == "" || token == "" {
		return mongo.Pipeline{}, nil, f.err
	}
	return mongo.Pipeline{{{Key: "$match", Value: bson.M{"text": bson.M{"$ne": "hidden"}}}}}, bson.M{"isBlockedByOther": bson.M{"$eq": bson.A{"$UUID", "absent"}}}, f.err
}

type profiles struct{}

func (profiles) LookupByUUID(field, as string) bson.M {
	return bson.M{"$lookup": bson.M{"from": "user-infos", "localField": field, "foreignField": "UUID", "as": as}}
}

func TestListCountsAfterFilteringAndPreservesAbsentAuthorAndHistoricVoteLookup(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	id := bson.NewObjectID()
	rows := []any{
		bson.M{"_id": id, "videoId": 5, "commentIndex": 2, "UUID": "absent", "text": "old", "content": "stored"},
		bson.M{"videoId": 5, "commentIndex": 1, "UUID": "present", "text": "first"},
		bson.M{"videoId": 5, "commentIndex": 3, "UUID": "present", "text": "hidden"},
	}
	if _, err := db.Collection("video-comments").InsertMany(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"UUID": "present", "username": "visible", "userBannerImage": "not-a-comment-field"}); err != nil {
		t.Fatal(err)
	}
	// The list lookup historically filters by UUID and invalidFlag only. The
	// transaction's distinct active-vote predicate must not be applied here.
	if _, err := db.Collection("video-comment-upvotes").InsertOne(ctx, bson.M{"commentId": id.Hex(), "UUID": "viewer", "invalidFlag": false, "deleteFlag": true}); err != nil {
		t.Fatal(err)
	}
	adapter := mongoadapters.ForDatabase(db)
	meter := new(pageMeter)
	s := List{Observer: meter, DB: adapter.Connection(), Adapter: adapter, Blocking: filter{}, Profiles: profiles{}}
	page, count, err := s.Comments(ctx, 5, 2, 1, "viewer", "token")
	if err != nil || count != 2 || len(page) != 1 || page[0]["UUID"] != "absent" || page[0]["content"] != "stored" ||
		page[0]["isBlockedByOther"] != true || page[0]["isUpvote"] != true || page[0]["isDownvote"] != false {
		t.Fatalf("filtered second page %+v, count %d, %v", page, count, err)
	}
	all, count, err := s.Comments(ctx, 5, 0, 1, "", "")
	if err != nil || count != 3 || len(all) != 3 || all[0]["text"] != "first" || all[1]["isUpvote"] != false {
		t.Fatalf("anonymous rows %+v, count %d, %v", all, count, err)
	}
	user, ok := all[0]["userInfo"].(bson.M)
	if !ok || len(user) != 1 || user["username"] != "visible" {
		t.Fatalf("list author projection %#v", all[0]["userInfo"])
	}
	if _, exists := all[0]["content"]; exists {
		t.Fatal("invented legacy content")
	}
	empty, count, err := s.Comments(ctx, 6, 1, 10, "", "")
	if err != nil || empty == nil || len(empty) != 0 || count != 0 {
		t.Fatal(empty, count, err)
	}
	if _, _, err := s.Comments(ctx, 5, math.MaxInt64, 2, "", ""); err == nil {
		t.Fatal("page offset overflow accepted")
	}
	failure := errors.New("filter read failed")
	s.Blocking = filter{failure}
	if _, _, err = s.Comments(ctx, 5, 1, 10, "viewer", "token"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if !slices.Equal(meter.outcomes, []string{"within", "unknown", "within", "over"}) {
		t.Fatal("observed page windows", meter.outcomes)
	}
}
