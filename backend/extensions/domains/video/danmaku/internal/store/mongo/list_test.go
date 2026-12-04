package persistence

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type filter struct{ err error }

func (f filter) ForHint(_ context.Context, uid int64, hint string) (RuleSet, error) {
	if uid != 7 || hint != "hint" {
		return RuleSet{}, f.err
	}
	hidden := "hidden"
	return RuleSet{Viewer: "viewer", Authors: []*string{&hidden}}, f.err
}
func TestPlaybackSortsUsesHintFieldsAndDefaultsUnknownHistoricalFont(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	items := []any{
		bson.M{"videoId": 9, "UUID": "later", "editDateTime": 40, "fontSize": "large"},
		bson.M{"videoId": 9, "UUID": "old", "editDateTime": 10, "fontSize": "unknown", "time": 0, "enableRainbow": false},
		bson.M{"videoId": 9, "UUID": "hidden", "editDateTime": 20},
	}
	if _, err := db.Collection("danmakus").InsertMany(ctx, items); err != nil {
		t.Fatal(err)
	}
	adapter := mongoadapters.ForDatabase(db)
	installSources(t, adapter)
	if _, err := db.Collection("fixture_rule_owner").InsertOne(ctx, bson.M{"type": "block", "value": "viewer", "operatorUUID": "old"}); err != nil {
		t.Fatal(err)
	}
	s := List{DB: adapter, Adapter: adapter, Policy: filter{}, Incoming: sources{}}
	got, err := s.Danmaku(ctx, 9, 7, "hint")
	if err != nil || len(got) != 2 || got[0]["UUID"] != "old" || got[0]["uuid"] != "old" || got[0]["fontSize"] != "medium" ||
		got[0]["enableRainbow"] != false || got[0]["isBlockedByOther"] != true || got[1]["fontSize"] != "large" {
		t.Fatal(got, err)
	}
	all, err := s.Danmaku(ctx, 9, 0, "")
	if err != nil || len(all) != 3 || all[1]["uuid"] != "hidden" || all[1]["fontSize"] != "medium" {
		t.Fatal(all, err)
	}
	if _, ok := all[0]["isBlockedByOther"]; ok {
		t.Fatal("anonymous playback unexpectedly has viewer field")
	}
	empty, err := s.Danmaku(ctx, 10, 0, "")
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal(empty, err)
	}
	failure := errors.New("block query unavailable")
	s.Policy = filter{failure}
	if _, err = s.Danmaku(ctx, 9, 7, "hint"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}
