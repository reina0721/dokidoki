package store

import (
	"errors"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestGroupKeepsInsertAndHistoricalIDsAfterRepeatedEdits(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	g := FeedGroups{Database: mongoadapters.ForDatabase(db)}
	for range 2 {
		row, err := g.edit(ctx, "owner", "sample", "group", "", 123)
		id, ok := row["_id"].(bson.ObjectID)
		if err != nil || !ok || id.Hex() != "49c6196739e597994d5a3534" {
			t.Fatal("new or repeated group key changed", err)
		}
	}
	old := bson.NewObjectID()
	if _, err := db.Collection("feed-groups").InsertOne(ctx, bson.M{"_id": old, "feedGroupUuid": "legacy", "feedGroupCreatorUuid": "owner"}); err != nil {
		t.Fatal(err)
	}
	row, err := g.edit(ctx, "owner", "legacy", "changed", "", 123)
	if err != nil || row["_id"] != old {
		t.Fatal("existing ID changed", err)
	}
}

func TestConcurrentGroupClaimAcrossWritersHasOneOwner(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	source := mongoadapters.ForDatabase(db)
	start := make(chan struct{})
	type result struct {
		owner string
		err   error
	}
	done := make(chan result, 2)
	for _, owner := range []string{"first", "second"} {
		g := FeedGroups{Database: source}
		go func() { <-start; _, err := g.edit(ctx, owner, "sample", "group", "", 123); done <- result{owner, err} }()
	}
	close(start)
	winner := ""
	for range 2 {
		got := <-done
		if got.err == nil {
			if winner != "" {
				t.Fatal("two owners acquired one group")
			}
			winner = got.owner
		} else if !errors.Is(got.err, mongo.ErrNoDocuments) && !mongo.IsDuplicateKeyError(got.err) {
			t.Fatal("unexpected claim outcome", got.err)
		}
	}
	var row struct {
		ID    bson.ObjectID `bson:"_id"`
		Owner string        `bson:"feedGroupCreatorUuid"`
	}
	c := db.Collection("feed-groups")
	if err := c.FindOne(ctx, bson.M{"feedGroupUuid": "sample"}).Decode(&row); err != nil || winner == "" || row.Owner != winner || row.ID.Hex() != "49c6196739e597994d5a3534" {
		t.Fatal("group ownership or ID changed", err)
	}
	if n, err := c.CountDocuments(ctx, bson.M{}); n != 1 || err != nil {
		t.Fatal("duplicate group", n, err)
	}
}
