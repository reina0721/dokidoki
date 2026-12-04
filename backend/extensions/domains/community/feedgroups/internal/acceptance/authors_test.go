package acceptance_test

import (
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestOwnedGroupDistinguishesEmptyAndMissingMemberLists(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	reader, err := feedgroups.BindAuthors(mongoadapters.ForDatabase(db).Connection())
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("feed-groups").InsertMany(ctx, []bson.M{{"feedGroupUuid": "empty", "feedGroupCreatorUuid": "a", "uuidList": bson.A{}}, {"feedGroupUuid": "absent", "feedGroupCreatorUuid": "a"}})
	if err != nil {
		t.Fatal(err)
	}
	members, err := reader.GroupAuthors(ctx, "a", "empty")
	if err != nil || members == nil || len(members) != 0 {
		t.Fatal(members, err)
	}
	for _, request := range [][2]string{{"a", "absent"}, {"b", "empty"}} {
		if _, err := reader.GroupAuthors(ctx, request[0], request[1]); !errors.Is(err, api.ErrMissing) {
			t.Fatal(request, err)
		}
	}
}
