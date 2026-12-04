package store

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type filter struct{ err error }

func (f filter) DanmakuFilter(_ context.Context, uid int64, hint string) (mongo.Pipeline, bson.M, error) {
	if uid != 7 || hint != "hint" {
		return nil, nil, f.err
	}
	return mongo.Pipeline{{{Key: "$match", Value: bson.M{"UUID": bson.M{"$ne": "hidden"}}}}}, bson.M{"isBlockedByOther": bson.M{"$literal": true}}, f.err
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
	s := List{DB: adapter.Connection(), Adapter: adapter, Blocking: filter{}}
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
	s.Blocking = filter{failure}
	if _, err = s.Danmaku(ctx, 9, 7, "hint"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}
