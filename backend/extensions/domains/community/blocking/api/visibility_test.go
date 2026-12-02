package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type identityFailure struct{ err error }

func (i identityFailure) ValidSession(context.Context, struct {
	UUID string
	UID  *int64
}, string) (bool, error) {
	return false, i.err
}
func (i identityFailure) HintUUID(context.Context, int64, string) (string, error) { return "", i.err }

func TestVisibilityReturnsViewerQueryErrorsAndEmptyAnonymousFragments(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	failure := errors.New("viewer lookup unavailable")
	var v api.Visibility
	v, err := blocking.RegisterVisibility(mongoadapters.ForDatabase(db), identityFailure{failure})
	if err != nil {
		t.Fatal(err)
	}
	p, f, err := v.CommentFilter(ctx, "", "")
	if err != nil || p == nil || len(p) != 0 || f == nil || len(f) != 0 {
		t.Fatalf("anonymous fragments %v,%v,%v", p, f, err)
	}
	p, f, err = v.CommentFilter(ctx, "known", "token")
	if !errors.Is(err, failure) || len(p) != 0 || len(f) != 0 {
		t.Fatalf("comment identity failure %v,%v,%v", p, f, err)
	}
	for _, filter := range []func(context.Context, int64, string) (mongo.Pipeline, bson.M, error){v.DanmakuFilter, v.HomepageFilter} {
		p, f, err = filter(ctx, 42, "hint")
		if !errors.Is(err, failure) || len(p) != 0 || len(f) != 0 {
			t.Fatalf("hint identity failure %v,%v,%v", p, f, err)
		}
	}
}
