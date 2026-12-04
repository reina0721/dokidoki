package store_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type viewer struct{ uuid string }

func (v *viewer) ProfileAccount(_ context.Context, subject struct {
	UUID string
	UID  *int64
}, _ string) (string, int64, error) {
	v.uuid = subject.UUID
	return v.uuid, 31, nil
}

func TestRegisteredSummaryUsesInjectedViewerToReadOldUIDVotes(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	if _, err := db.Collection("video-upvotes").InsertOne(ctx, bson.M{"videoId": 19, "uid": 31, "invalidFlag": false}); err != nil {
		t.Fatal(err)
	}
	actor := &viewer{}
	reader, err := votes.BindVoteReader(votes.SummaryInputs{Connection: mongoadapters.ForDatabase(db).Connection(), Accounts: actor})
	if err != nil {
		t.Fatal(err)
	}
	s, err := votes.SelectSummary(reader)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Votes(ctx, 19, "existing")
	if err != nil || actor.uuid != "existing" || !got.Upvoted || got.Upvotes != 1 || got.Downvoted || got.Downvotes != 0 {
		t.Fatal(got, actor, err)
	}
}
