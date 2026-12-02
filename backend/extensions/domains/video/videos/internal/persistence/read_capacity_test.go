package persistence

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/profileprojection"
	"github.com/reina0721/dokidoki/backend/tests/support/readplan"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestPendingReadCapacity(t *testing.T) {
	f := readplan.New(t)
	a := mongoadapters.ForDatabase(f.DB)
	f.Seed(t, "videos", 1024, func(i int) bson.M {
		return bson.M{"videoId": i + 1, "uploaderId": i % 3, "pendingReview": i%32 == 0, "editDateTime": i, "image": nil}
	})
	f.Seed(t, "user-infos", 1, func(int) bson.M { return bson.M{"uid": 1, "username": "fixture"} })
	if err := EnsureIndexes(f.Context, f.DB, struct{ Indexes }{a}); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureUniqueFields(f.Context, f.DB.Collection("user-infos"), "uid"); err != nil {
		t.Fatal(err)
	}
	reader := Reader{DB: a, Docs: a, Profiles: profileprojection.New(t, a)}
	read := func(ctx context.Context) (readplan.Result, error) {
		rows, err := reader.PendingVideoList(ctx)
		return readplan.Result{Rows: rows}, err
	}
	old := f.Measure(t, "pending.old", read)
	if err := EnsureIndexes(f.Context, f.DB, a); err != nil {
		t.Fatal(err)
	}
	current := f.Measure(t, "pending.current", read)
	if len(current.Rows) != 32 || current.Rows[0]["editDateTime"] != int32(992) {
		t.Fatal("pending order or count")
	}
	if v, present := current.Rows[0]["uploaderInfo"]; !present || v != nil {
		t.Fatal("orphan uploader must be null")
	}
	f.Compare(t, old, current, 1, 64, 64)
	f.Cancel(t, read)
}
