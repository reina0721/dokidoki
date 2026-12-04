package acceptance

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"context"
	"testing"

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
	s, err := summaryOf(mongoadapters.ForDatabase(db), actor)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Votes(ctx, 19, "existing")
	if err != nil || actor.uuid != "existing" || !got.Upvoted || got.Upvotes != 1 || got.Downvoted || got.Downvotes != 0 {
		t.Fatal(got, actor, err)
	}
}

func summaryOf(db store.Database, accounts ballot.Accounts) (api.Reader, error) {
	return votes.SelectSummary(votes.SummaryInputs{Store: store.Votes{DB: db}, Accounts: accounts})
}

type testJoined struct{}

func (testJoined) RequireJoined(ctx context.Context) error {
	if mongo.SessionFromContext(ctx) == nil {
		return errors.New("missing vote transaction")
	}
	return nil
}
