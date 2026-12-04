package persistence

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type voteClock struct{ time.Time }

func (c voteClock) Now() time.Time { return c.Time }

func TestOppositeVotesSerializeAndRestoreAccountLockAndVoteClock(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	at := time.UnixMilli(1893455999123)
	l := ballot.Ledger{Facts: Facts{Votes: Votes{DB: a}, Boundary: testJoined{}}, Tx: a, Locks: principals.New(t, a), Clock: voteClock{at}}
	if err := Ensure(ctx, db, a); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "viewer", "uid": 7, "token": "valid", "_blockWriteLock": bson.M{"original": true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ChangeVideoVote(ctx, 8, "viewer", "old", false, false); !errors.Is(err, api.ErrInvalidSession) {
		t.Fatal(err)
	}
	if _, err := l.ChangeVideoVote(ctx, 8, "nobody", "valid", false, false); !errors.Is(err, api.ErrMissingUID) {
		t.Fatal(err)
	}
	if _, err := db.Collection(upvotes).InsertMany(ctx, []any{
		bson.M{"videoId": 8, "uid": 7, "UUID": "foreign", "invalidFlag": false, "upvoteTime": 14},
		bson.M{"videoId": 8, "uid": 7, "invalidFlag": false, "upvoteTime": 21, "editDateTime": 21},
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := l.ChangeVideoVote(ctx, 8, "viewer", "valid", false, false); n != 2 || !errors.Is(err, api.ErrExists) {
		t.Fatal(n, err)
	}
	if err := db.Collection(upvotes).FindOne(ctx, bson.M{"videoId": 8, "UUID": "viewer", "upvoteTime": 21, "editDateTime": 21, "invalidFlag": false}).Err(); err != nil {
		t.Fatal(err)
	}
	if n, err := l.ChangeVideoVote(ctx, 8, "viewer", "valid", false, true); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if err := db.Collection(upvotes).FindOne(ctx, bson.M{"UUID": "viewer", "videoId": 8, "upvoteTime": 21, "editDateTime": at.UnixMilli(), "invalidFlag": true}).Err(); err != nil {
		t.Fatal("retired vote has incorrect business timestamps", err)
	}
	if err := db.Collection(upvotes).FindOne(ctx, bson.M{"UUID": "foreign", "invalidFlag": false, "upvoteTime": 14}).Err(); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 8)
	var group sync.WaitGroup
	for i := range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			_, err := l.ChangeVideoVote(ctx, 9, "viewer", "valid", i%2 == 0, false)
			results <- err
		}()
	}
	close(start)
	group.Wait()
	close(results)
	for err := range results {
		if err != nil && !errors.Is(err, api.ErrExists) {
			t.Fatal(err)
		}
	}
	var active int64
	for _, collection := range []string{upvotes, downvotes} {
		c := db.Collection(collection)
		rows, err := c.CountDocuments(ctx, bson.M{"videoId": 9, "UUID": "viewer"})
		if err != nil || rows != 1 {
			t.Fatal(collection, rows, err)
		}
		n, err := c.CountDocuments(ctx, bson.M{"videoId": 9, "invalidFlag": false})
		if err != nil {
			t.Fatal(err)
		}
		active += n
	}
	if active != 1 {
		t.Fatal("active votes across both collections", active)
	}
	if err := db.Collection("user-auths").FindOne(ctx, bson.M{"UUID": "viewer", "_blockWriteLock": bson.M{"original": true}}).Err(); err != nil {
		t.Fatal("owner preimage", err)
	}
}

type testJoined struct{}

func (testJoined) RequireJoined(ctx context.Context) error {
	if mongo.SessionFromContext(ctx) == nil {
		return errors.New("missing vote transaction")
	}
	return nil
}
