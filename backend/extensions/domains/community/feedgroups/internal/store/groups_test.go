package store

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestFeedGroupsMembershipAndMultikeyIndex(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()

	if err := EnsureIndex(docconn.Adapters{})(ctx, db); err != nil {
		t.Fatalf("EnsureIndex: %v", err)
	}
	specs, err := db.Collection("feed-groups").Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatalf("list indexes: %v", err)
	}
	foundMultikey := false
	for _, sp := range specs {
		var keys bson.D
		if err := bson.Unmarshal(sp.KeysDocument, &keys); err != nil {
			t.Fatal(err)
		}
		if len(keys) == 2 && keys[0].Key == "feedGroupCreatorUuid" && keys[1].Key == "uuidList" {
			foundMultikey = true
			break
		}
	}
	if !foundMultikey {
		t.Fatalf("expected multikey index (feedGroupCreatorUuid, uuidList) on feed-groups, got %+v", specs)
	}

	col := db.Collection("feed-groups")
	_, err = col.InsertMany(ctx, []any{
		bson.M{
			"feedGroupUuid":        "grp-1",
			"feedGroupCreatorUuid": "owner-a",
			"feedGroupName":        "Close Friends",
			"uuidList":             []string{"member-1", "member-2"},
			"createDateTime":       int64(100),
			"editDateTime":         int64(100),
		},
		bson.M{
			"feedGroupUuid":        "grp-2",
			"feedGroupCreatorUuid": "owner-a",
			"feedGroupName":        "Art",
			"uuidList":             []string{"member-3"},
			"createDateTime":       int64(101),
			"editDateTime":         int64(101),
		},
		bson.M{
			"feedGroupUuid":        "grp-other",
			"feedGroupCreatorUuid": "owner-b",
			"feedGroupName":        "Other",
			"uuidList":             []string{"member-1"},
			"createDateTime":       int64(102),
			"editDateTime":         int64(102),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	fg := &FeedGroups{Database: conn}
	ok, err := fg.IsMemberOfAny(ctx, "owner-a", []string{"grp-2", "grp-1"}, "member-2")
	if err != nil || !ok {
		t.Fatalf("expected member-2 in owner-a's groups: ok=%v err=%v", ok, err)
	}
	ok, err = fg.IsMemberOfAny(ctx, "owner-a", []string{"grp-2"}, "member-2")
	if err != nil || ok {
		t.Fatalf("expected member-2 NOT in grp-2: ok=%v err=%v", ok, err)
	}
	ok, err = fg.IsMemberOfAny(ctx, "owner-a", []string{"grp-other"}, "member-1")
	if err != nil || ok {
		t.Fatalf("expected cross-owner group check to be false: ok=%v err=%v", ok, err)
	}
	ok, err = fg.IsMemberOfAny(ctx, "owner-a", nil, "member-1")
	if err != nil || ok {
		t.Fatalf("expected empty groupIDs to be false: ok=%v err=%v", ok, err)
	}
}
