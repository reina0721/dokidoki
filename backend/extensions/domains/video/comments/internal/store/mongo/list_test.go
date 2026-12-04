package persistence

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"math"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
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

func (f filter) ForSession(_ context.Context, actor, token string) (RuleSet, error) {
	if actor == "" || token == "" {
		return RuleSet{}, f.err
	}
	return RuleSet{Viewer: actor, Keywords: []string{"^hidden$"}}, f.err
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
	if _, err := db.Collection("fixture_author_owner").InsertOne(ctx, bson.M{"UUID": "present", "username": "visible", "userBannerImage": "not-a-comment-field"}); err != nil {
		t.Fatal(err)
	}
	// The list lookup historically filters by UUID and invalidFlag only. The
	// transaction's distinct active-vote predicate must not be applied here.
	if _, err := db.Collection("video-comment-upvotes").InsertOne(ctx, bson.M{"commentId": id.Hex(), "UUID": "viewer", "invalidFlag": false, "deleteFlag": true}); err != nil {
		t.Fatal(err)
	}
	adapter := mongoadapters.ForDatabase(db)
	installSources(t, adapter)
	if _, err := db.Collection("fixture_rule_owner").InsertOne(ctx, bson.M{"type": "block", "value": "viewer", "operatorUUID": "absent"}); err != nil {
		t.Fatal(err)
	}
	meter := new(pageMeter)
	s := List{Observer: meter, DB: adapter, Adapter: adapter, Policy: filter{}, Incoming: sources{}, Profiles: sources{}}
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
	s.Policy = filter{failure}
	if _, _, err = s.Comments(ctx, 5, 1, 10, "viewer", "token"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if !slices.Equal(meter.outcomes, []string{"within", "unknown", "within", "over"}) {
		t.Fatal("observed page windows", meter.outcomes)
	}
}
