package indexrepair

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
	"time"
)

type nativeBoundary struct{ client *mongo.Client }

func (b nativeBoundary) RequireJoined(ctx context.Context) error {
	s := mongo.SessionFromContext(ctx)
	if s == nil || !s.TransactionRunning() {
		return transaction.ErrNotJoined
	}
	if s.Client() != b.client {
		return transaction.ErrForeignOwner
	}
	return nil
}
func TestMongoReviewCommitsGenerationAndReceiptWithBusinessTransaction(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	host := mongoadapters.ForDatabase(db)
	r := Review{Ledger: New(host, Settings{Lease: time.Minute, Hold: time.Millisecond}), Boundary: nativeBoundary{db.Client()}}
	if e := r.Prepare(ctx); e != nil {
		t.Fatal(e)
	}
	intent := api.ReviewIntent{OperationID: "op-one", Actor: "$original", UID: 9, Revision: 4, Identity: "source", Change: api.Approve, Publish: true}
	if _, e := r.BeginReview(ctx, 7, intent); !errors.Is(e, transaction.ErrNotJoined) {
		t.Fatal(e)
	}
	var g int64
	start := func(tx context.Context) error { var e error; g, e = r.BeginReview(tx, 7, intent); return e }
	rollback := errors.New("rollback")
	if e := host.Within(ctx, func(tx context.Context) error {
		if e := start(tx); e != nil {
			return e
		}
		return rollback
	}); e != rollback {
		t.Fatal(e)
	}
	if e := host.Within(ctx, start); e != nil || g != 1 {
		t.Fatal(e, g)
	}
	var raw bson.M
	if e := db.Collection(WorkCollection).FindOne(ctx, bson.M{"_id": 7, "review.actor": "$original", "review.operation": "op-one", "review.revision": 4}).Decode(&raw); e != nil {
		t.Fatal(e)
	}
	due(t, db, 7)
	if _, ok, e := r.Claim(ctx); ok || e != nil {
		t.Fatal("stole synchronous claim", ok, e)
	}
	finish := func(tx context.Context) error {
		if e := r.GuardReview(tx, 7, g); e != nil {
			return e
		}
		return r.ConfirmReview(tx, 7, g)
	}
	if e := host.Within(ctx, func(tx context.Context) error {
		if e := finish(tx); e != nil {
			return e
		}
		return rollback
	}); e != rollback {
		t.Fatal(e)
	}
	if yes, e := r.ReviewCommitted(ctx, 7, g, "op-one"); yes || e != nil {
		t.Fatal(yes, e)
	}
	if e := host.Within(ctx, finish); e != nil {
		t.Fatal(e)
	}
	intent.OperationID = "op-two"
	if e := host.Within(ctx, start); e != nil || g != 2 {
		t.Fatal(g, e)
	}
	if yes, e := r.ReviewCommitted(ctx, 7, 1, "op-one"); !yes || e != nil {
		t.Fatal(yes, e)
	}
	if e := host.Within(ctx, func(tx context.Context) error { return r.GuardReview(tx, 7, 1) }); !errors.Is(e, transaction.ErrConflict) {
		t.Fatal(e)
	}
	_, e := db.Collection(WorkCollection).UpdateOne(ctx, bson.M{"_id": 7}, bson.M{"$set": bson.M{"syncUntil": time.Unix(0, 0), "dueAt": time.Unix(0, 0)}})
	if e != nil {
		t.Fatal(e)
	}
	if e := host.Within(ctx, finish); !errors.Is(e, transaction.ErrConflict) {
		t.Fatal(e)
	}
	c, ok, e := r.Claim(ctx)
	if e != nil || !ok || c.Generation != 2 {
		t.Fatal(c, ok, e)
	}
}
