package store

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type editClock struct{ time.Time }

func (c editClock) Now() time.Time { return c.Time }

func TestInsertRetainsZeroTimeFalseRainbowAndCanonicalAuthorFields(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	edited := time.UnixMilli(1893455999123)
	s := Writer{DB: mongoadapters.ForDatabase(db).Connection(), Clock: editClock{edited}}
	video, at, rainbow := 23.5, 0.0, false
	err := s.InsertDanmaku(ctx, "sender", 17, playback.Input{VideoID: &video, Time: &at, Text: "old", Color: "fff", FontSize: "small", Mode: "rtl", Rainbow: &rainbow})
	if err != nil {
		t.Fatal(err)
	}
	var row bson.M
	if err = db.Collection("danmakus").FindOne(ctx, bson.M{"videoId": 23.5, "time": 0, "enableRainbow": false, "uid": 17, "UUID": "sender", "__v": 0, "editDateTime": edited.UnixMilli()}).Decode(&row); err != nil {
		t.Fatal(err)
	}
	if len(row) != 12 || row["mode"] != "rtl" || row["fontSize"] != "small" || row["color"] != "fff" || row["text"] != "old" {
		t.Fatal(row)
	}
}
