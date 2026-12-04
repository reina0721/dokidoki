package store

import (
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestWatchLocalDayIncludesBothMidnightsAcrossDST(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	src := mongoadapters.ForDatabase(db)
	writer := NewWriter(dbconn.New(src.Database))
	records := db.Collection("video-watch-records")
	for _, tc := range []struct {
		day     time.Time
		length  time.Duration
		firstID int64
	}{
		{time.Date(2025, 3, 9, 0, 0, 0, 0, location), 23 * time.Hour, 10},
		{time.Date(2025, 11, 2, 0, 0, 0, 0, location), 25 * time.Hour, 20},
	} {
		next := tc.day.AddDate(0, 0, 1)
		if next.Sub(tc.day) != tc.length {
			t.Fatal("incorrect DST fixture", tc.day, next)
		}
		for i, point := range []time.Time{tc.day.Add(-time.Millisecond), tc.day, next, next.Add(time.Millisecond)} {
			video := tc.firstID + int64(i)
			if _, err := records.InsertOne(ctx, bson.M{"UUID": "viewer", "uid": int64(3), "videoId": video, "watchDateTime": point.UnixMilli()}); err != nil {
				t.Fatal(err)
			}
			if err := writer.RecordWatch(ctx, "viewer", 3, video, tc.day.Add(12*time.Hour)); err != nil {
				t.Fatal(err)
			}
			want := int64(1)
			if point.Before(tc.day) || point.After(next) {
				want = 2
			}
			count, err := records.CountDocuments(ctx, bson.M{"videoId": video})
			if err != nil || count != want {
				t.Fatalf("%s compared to %s: records %d, want %d, err %v", point, tc.day, count, want, err)
			}
		}
	}
}
