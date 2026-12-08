package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestInspectionAndRepairCounters(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.relationships", store.Schema())

	insp := Inspection(ds)
	if !insp.Valid() || insp.ID != "relationships" {
		t.Fatalf("invalid inspection: %+v", insp)
	}
	findings, err := insp.Inspect(ctx)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	for _, f := range findings {
		if f.Class == "index.missing-definition" && f.Count > 0 {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
	}

	// Seed two public edges and one whisper edge, plus a stale orphan counter row.
	edges := ds.Collection("followings")
	if err := edges.InsertMany(ctx, []any{
		datastore.Document{"followerUuid": "u1", "followingUuid": "u2", "relationType": "normal", "followingType": "normal"},
		datastore.Document{"followerUuid": "u1", "followingUuid": "u3", "relationType": "whisper", "followingType": "whisper"},
		datastore.Document{"followerUuid": "u2", "followingUuid": "u1", "relationType": "special", "followingType": "special"},
	}, true); err != nil {
		t.Fatalf("seed edges: %v", err)
	}
	if err := ds.Collection("relationship-counters").InsertOne(ctx, datastore.Document{
		"_id":            "u9",
		"followingCount": int64(5),
		"followersCount": int64(3),
	}); err != nil {
		t.Fatalf("seed orphan counter: %v", err)
	}

	rep, err := Repair(ds)
	if err != nil {
		t.Fatalf("Repair: %v", err)
	}
	cp := port.Checkpoint{Owner: rep.ID, Version: rep.Version}
	done := false
	for steps := 0; !done && steps < 20; steps++ {
		cp, done, err = rep.Step(ctx, cp, port.Batch{Limit: 2, Apply: true})
		if err != nil {
			t.Fatalf("Repair.Step(%d): %v", steps, err)
		}
	}
	if !done {
		t.Fatalf("repair did not complete within 20 steps: %+v", cp)
	}
	if cp.Changed < 4 {
		t.Fatalf("expected >=4 counter reconciliations, got %+v", cp)
	}

	checkCounter := func(id string, wantFollowing, wantFollowers int64) {
		t.Helper()
		var got struct {
			Following int64 `store:"followingCount"`
			Followers int64 `store:"followersCount"`
		}
		if err := ds.Collection("relationship-counters").FindOne(ctx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &got); err != nil {
			t.Fatalf("counter %s: %v", id, err)
		}
		if got.Following != wantFollowing || got.Followers != wantFollowers {
			t.Fatalf("counter %s = (%d, %d), want (%d, %d)", id, got.Following, got.Followers, wantFollowing, wantFollowers)
		}
	}
	checkCounter("u1", 1, 1)
	checkCounter("u2", 1, 1)
	checkCounter("u3", 0, 0)
	checkCounter("u9", 0, 0)
}
