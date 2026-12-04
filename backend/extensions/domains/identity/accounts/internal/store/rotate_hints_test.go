package store_test

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type fixedWall struct{ at time.Time }

func (c fixedWall) Now() time.Time { return c.at }
func TestRotateHintsGenerationFailureRollsBackFlushedBatch(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	adapter := mongoadapters.ForDatabase(db)
	repo := store.New(adapter.Connection(), adapter)
	users := db.Collection("user-auths")
	rows := make([]any, 201)
	for i := range rows {
		rows[i] = bson.M{"_id": i, "userDataBootstrapHint": "unchanged", "editDateTime": int64(10)}
	}
	if _, err := users.InsertMany(ctx, rows); err != nil {
		t.Fatal(err)
	}
	check := func(filter bson.M) {
		t.Helper()
		count, err := users.CountDocuments(ctx, filter)
		if err != nil || count != 201 {
			t.Fatalf("matched %d account rows", count)
		}
	}
	interrupted := errors.New("generation interrupted")
	wall := fixedWall{time.UnixMilli(9)}
	calls := 0
	gen := func() (string, error) {
		calls++
		if calls == 201 {
			return "", interrupted
		}
		return "generated-" + strconv.Itoa(calls), nil
	}
	n, err := repo.RotateHintsWith(ctx, gen, wall)
	if n != 0 || !errors.Is(err, interrupted) || calls != 201 {
		t.Fatal("partial transaction count or error")
	}
	check(bson.M{"userDataBootstrapHint": "unchanged", "editDateTime": int64(10)})
	n, err = repo.RotateHintsWith(ctx, gen, wall)
	if n != 201 || err != nil {
		t.Fatal("complete transaction failed")
	}
	check(bson.M{"userDataBootstrapHint": bson.M{"$ne": "unchanged"}, "editDateTime": int64(9)})
}
