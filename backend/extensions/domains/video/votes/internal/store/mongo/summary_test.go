package persistence

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVotesReadActiveNumericUIDIncludingLegacyDocuments(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	rows := []any{
		bson.M{"videoId": 1, "uid": 7, "invalidFlag": false},
		bson.M{"videoId": 1, "uid": 8, "UUID": "other", "invalidFlag": false},
		bson.M{"videoId": 1, "uid": 9, "invalidFlag": true},
		bson.M{"videoId": 1, "uid": 10},
		bson.M{"videoId": 2, "uid": 7, "invalidFlag": false},
	}
	if _, err := db.Collection("video-upvotes").InsertMany(ctx, rows); err != nil {
		t.Fatal(err)
	}
	s := Votes{DB: mongoadapters.ForDatabase(db)}
	viewer := ballot.SubjectViewer{Accounts: principals.New(t, mongoadapters.ForDatabase(db))}
	if uid, err := viewer.ViewerUID(ctx, "unknown"); uid != 0 || err != nil {
		t.Fatal("absent viewer should retain public totals", uid, err)
	}
	for _, tc := range []struct {
		uid   int64
		down  bool
		count int64
		mine  bool
	}{{7, false, 2, true}, {0, false, 2, false}, {9, false, 2, false}, {7, true, 0, false}} {
		count, mine, err := s.Direction(ctx, 1, tc.uid, tc.down)
		if err != nil || count != tc.count || mine != tc.mine {
			t.Errorf("%+v: got %d, %t, %v", tc, count, mine, err)
		}
	}
}
