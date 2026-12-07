package store

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestLateIssueReplayAndConcurrentBusinessRollbackAreNonDestructive(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	pool := mongoadapters.ForDatabase(db)
	s := New(docconn.New(pool.Database))
	now := time.Now().UTC().Truncate(time.Millisecond)
	const name = "known-generation"
	r := api.Reservation{ID: name, Name: name, Owner: "7", Purpose: "avatar", Created: now.Add(-time.Hour), Expires: now.Add(-time.Minute)}
	if nested := pool.Within(ctx, func(tx context.Context) error { return s.Reserve(tx, r) }); nested == nil {
		t.Fatal("issued in an outer uncommitted transaction")
	}
	if err := s.Reserve(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err := s.Reserve(ctx, r); err == nil {
		t.Fatal("collision would repeat an upstream creation")
	}
	attach := func(ctx context.Context, who, entity string) error {
		return s.Attach(ctx, who, "avatar", entity, "avatar", name)
	}
	// Decoupled multi-store Attach works directly without requiring a caller transaction.
	if err := attach(ctx, "7", "profile/undo"); err != nil {
		t.Fatalf("decoupled attach failed: %v", err)
	}
	// Explicit compensation removes the detached reference cleanly.
	if err := s.Detach(ctx, "7", "avatar", "profile/undo", "avatar"); err != nil {
		t.Fatalf("compensating detach failed: %v", err)
	}
	// A valid old client may submit before the service has recorded the grant.
	for _, entity := range []string{"profile/1", "profile/2"} {
		if e := attach(ctx, "7", entity); e != nil {
			t.Fatal(e)
		}
	}
	if err := s.Finish(ctx, name, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(ctx, name, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(ctx, name, true); err != nil {
		t.Fatal("replayed confirmation", err)
	}
	if err := s.Finish(ctx, name, false); err == nil {
		t.Fatal("late uncertainty rewound an issued reservation")
	}
	if err := s.Finish(ctx, "an-unknown-token", true); err == nil {
		t.Fatal("unsolicited success created an asset")
	}
	for range 2 {
		facts, err := s.Report().Count(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		for _, f := range facts {
			got[f.Class] = f.Count
		}
		if got["issued"] != 1 || got["pending"] != 2 || got["past-ticket-expiry"] != 1 {
			t.Fatal("wrong expired or shared reference report", got)
		}
	}
	unsettled := "uncertain-ticket"
	if e := s.Reserve(ctx, api.Reservation{ID: unsettled, Owner: "7", Purpose: "avatar", Created: now.Add(-3 * time.Minute)}); e != nil {
		t.Fatal(e)
	}
	if e := s.Finish(ctx, unsettled, false); e != nil {
		t.Fatal(e)
	}
	facts, e := s.Report().Count(ctx, now)
	if e != nil {
		t.Fatal(e)
	}
	var age int64
	for _, f := range facts {
		if f.Class == "oldest-pending-age-seconds" {
			age = f.Count
		}
	}
	if age != 180 {
		t.Fatal("unexpected unresolved age", age)
	}
	// Detaching one of several live uses cannot reclaim the object.
	if err := pool.Within(ctx, func(tx context.Context) error { return s.Detach(tx, "7", "avatar", "profile/1", "avatar") }); err != nil {
		t.Fatal(err)
	}
	n, err := db.Collection(references).CountDocuments(ctx, bson.M{})
	if err != nil || n != 1 {
		t.Fatal("wrong remaining references", n, err)
	}
	if err = db.Collection(reservations).FindOne(ctx, bson.M{"status": "issued", "generation": int64(1)}).Err(); err != nil {
		t.Fatal("reports or detach destroyed a valid object", err)
	}
}
