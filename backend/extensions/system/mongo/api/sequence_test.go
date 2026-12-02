package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestSequenceUsesCallerTransactionAndExistingUpdate(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	a := Adapters{}
	inc := bson.M{"$inc": bson.M{"sequenceValue": 1}}
	if _, err := a.AdvanceSequence(ctx, db, "sample", inc, false); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal("unseeded sequence", err)
	}
	if got, err := a.AdvanceSequence(ctx, db, "sample", inc, true); got != 1 || err != nil {
		t.Fatal(got, err)
	}
	rollback := errors.New("rollback test")
	err := Within(ctx, db, func(tx context.Context) error {
		floor := mongo.Pipeline{{{Key: "$set", Value: bson.M{"sequenceValue": bson.M{"$add": bson.A{bson.M{"$max": bson.A{"$sequenceValue", int64(70)}}, 1}}}}}}
		got, err := a.AdvanceSequence(tx, db, "sample", floor, false)
		if err != nil {
			return err
		}
		if got != 71 {
			t.Fatalf("pipeline postimage = %d", got)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	got, err := a.AdvanceSequence(ctx, db, "sample", inc, false)
	if got != 2 || err != nil {
		t.Fatal("rolled back increment leaked", got, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.AdvanceSequence(canceled, db, "sample", inc, true); !errors.Is(err, context.Canceled) {
		t.Fatal("lost cancellation", err)
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "sample", "sequenceValue": int64(2)}).Err(); err != nil {
		t.Fatal("canceled operation altered the counter", err)
	}
}
