package acceptance_test

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestReadCapabilitiesPreserveDuplicateAndMissingAuthors(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	var following api.Following
	var feed api.FeedAuthors
	ports, err := relationships.BindRead(mongoadapters.ForDatabase(db).Connection())
	following, feed = ports.Following, ports.FeedAuthors
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("followings").InsertMany(ctx, []bson.M{
		{"followerUuid": "owner", "followingUuid": "twice"}, {"followerUuid": "owner", "followingUuid": "twice"}, {"followerUuid": "owner", "followingUuid": "unique"}, {"followerUuid": "owner"}, {"followerUuid": "other", "followingUuid": "foreign"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		want   bool
	}{{"twice", false}, {"unique", true}, {"foreign", false}} {
		ok, err := following.IsFollowing(ctx, "owner", tc.target)
		if err != nil || ok != tc.want {
			t.Fatalf("following %s = %v, %v", tc.target, ok, err)
		}
	}
	authors, err := feed.FollowingAuthors(ctx, "owner")
	slices.Sort(authors)
	if err != nil || !slices.Equal(authors, []string{"twice", "twice", "unique"}) {
		t.Fatalf("authors %v, %v", authors, err)
	}
}
