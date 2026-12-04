package store

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"strconv"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/readplan"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestHistoryReadCapacity(t *testing.T) {
	f := readplan.New(t)
	a := mongoadapters.ForDatabase(f.DB)
	f.Seed(t, "browsing-histories", 1024, func(i int) bson.M {
		row := bson.M{"uid": i % 32, "category": "video", "id": strconv.Itoa(i + 1), "lastUpdateDateTime": i}
		if i%64 == 0 {
			row["anchor"] = nil
		}
		return row
	})
	f.Seed(t, "videos", 1024, func(i int) bson.M { return bson.M{"videoId": i + 1, "title": "Review", "uploaderId": 1} })
	f.Seed(t, "user-infos", 1, func(int) bson.M { return bson.M{"uid": 1, "username": "fixture"} })
	if err := a.EnsureUniqueFields(f.Context, f.DB.Collection("videos"), "videoId"); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureUniqueFields(f.Context, f.DB.Collection("user-infos"), "uid"); err != nil {
		t.Fatal(err)
	}
	reader := NewFilter(dbconn.New(a.Database), nil)
	read := func(ctx context.Context) (readplan.Result, error) {
		rows, err := reader.FilterBrowsingHistory(ctx, 0, "^review$")
		if err != nil {
			return readplan.Result{}, err
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return readplan.Result{}, err
		}
		var result readplan.Result
		err = json.Unmarshal(raw, &result.Rows)
		return result, err
	}
	old := f.Measure(t, "history.old", read)
	if err := EnsureLookup(a)(f.Context, f.DB); err != nil {
		t.Fatal(err)
	}
	current := f.Measure(t, "history.current", read)
	if len(current.Rows) != 32 || current.Rows[0]["ID"] != float64(993) {
		t.Fatal("history order or number")
	}
	f.Compare(t, old, current, 1, 96, 100)
	f.Cancel(t, read)
}
