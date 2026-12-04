package store_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type detailRead interface {
	Votes(context.Context, int64, string) (struct {
		Upvotes, Downvotes int64
		Upvoted, Downvoted bool
	}, error)
}

func TestDetailReadUsesStructuralContractAndAnonymousTotals(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	if _, err := db.Collection("video-downvotes").InsertOne(ctx, bson.M{"videoId": 2, "invalidFlag": false, "uid": 7}); err != nil {
		t.Fatal(err)
	}
	reader, err := votes.BindVoteReader(votes.SummaryInputs{Connection: mongoadapters.ForDatabase(db).Connection(), Accounts: nil})
	if err != nil {
		t.Fatal(err)
	}
	summary, err := votes.SelectSummary(reader)
	if err != nil {
		t.Fatal(err)
	}
	var detail detailRead = summary
	got, err := detail.Votes(ctx, 2, "")
	if err != nil || got.Downvotes != 1 || got.Upvotes != 0 || got.Downvoted || got.Upvoted {
		t.Fatalf("anonymous detail votes %+v, %v", got, err)
	}
}
