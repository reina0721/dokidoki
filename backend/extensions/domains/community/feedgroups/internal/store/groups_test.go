package store

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestFeedGroupsMembershipAndMultikeyIndex(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.feedgroups", Schema())

	stats, err := ds.Inspect(ctx, "feed-groups")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	foundMultikey := false
	for _, idx := range stats.Indexes {
		if len(idx.Keys) == 2 {
			k0, _, _ := strings.Cut(idx.Keys[0], ":")
			k1, _, _ := strings.Cut(idx.Keys[1], ":")
			if k0 == "feedGroupCreatorUuid" && k1 == "uuidList" {
				foundMultikey = true
				break
			}
		}
	}
	if !foundMultikey {
		t.Fatalf("expected multikey index (feedGroupCreatorUuid, uuidList) on feed-groups, got %+v", stats.Indexes)
	}

	col := ds.Collection("feed-groups")
	if err := col.InsertMany(ctx, []any{
		datastore.Document{
			"feedGroupUuid":        "grp-1",
			"feedGroupCreatorUuid": "owner-a",
			"feedGroupName":        "Close Friends",
			"uuidList":             []string{"member-1", "member-2"},
			"createDateTime":       int64(100),
			"editDateTime":         int64(100),
		},
		datastore.Document{
			"feedGroupUuid":        "grp-2",
			"feedGroupCreatorUuid": "owner-a",
			"feedGroupName":        "Art",
			"uuidList":             []string{"member-3"},
			"createDateTime":       int64(101),
			"editDateTime":         int64(101),
		},
		datastore.Document{
			"feedGroupUuid":        "grp-other",
			"feedGroupCreatorUuid": "owner-b",
			"feedGroupName":        "Other",
			"uuidList":             []string{"member-1"},
			"createDateTime":       int64(102),
			"editDateTime":         int64(102),
		},
	}, true); err != nil {
		t.Fatal(err)
	}

	fg := &FeedGroups{Store: ds}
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
