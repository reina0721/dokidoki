package store

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestPartFilterClauseBackwardCompatibility(t *testing.T) {
	// Part 1 (and default 0) must match legacy docs where partId is missing or 0.
	for _, p := range []int{0, 1} {
		clause := partFilterClause(p)
		orList, ok := clause["$or"].(bson.A)
		if !ok || len(orList) != 3 {
			t.Fatalf("part %d: expected 3-branch legacy $or filter, got %#v", p, clause)
		}
	}
	// Part > 1 must match exact partId.
	clause2 := partFilterClause(2)
	if clause2["partId"] != 2 {
		t.Fatalf("part 2: expected exact match, got %#v", clause2)
	}
}

func TestCombineFilterPreservesIndependentOrClauses(t *testing.T) {
	combined := combineFilter(
		bson.M{"videoUuid": "vid-1"},
		partFilterClause(1),
		poolFilterClause(api.PoolStandard),
	)
	andList, ok := combined["$and"].(bson.A)
	if !ok || len(andList) != 3 {
		t.Fatalf("expected 3 clauses inside $and, got %#v", combined)
	}
}

func TestToAPIItemNormalizesLegacyDefaultsAndHighWeight(t *testing.T) {
	legacy := danmakuDoc{
		DanmakuID:   "d-1",
		VideoUUID:   "v-1",
		Text:        "hello",
		UpvoteCount: 12,
		CreatedAt:   1700000000000, // 2023-11-14T22:13:20Z
	}
	item := toAPIItem(legacy, 10)
	if item.PartID != 1 {
		t.Fatalf("expected legacy partId normalized to 1, got %d", item.PartID)
	}
	if item.Pool != api.PoolStandard {
		t.Fatalf("expected legacy pool normalized to standard, got %q", item.Pool)
	}
	if !item.HighWeight {
		t.Fatal("expected highWeight=true when upvoteCount 12 >= threshold 10")
	}
	if item.DayKey != "2023-11-14" {
		t.Fatalf("expected dayKey 2023-11-14, got %q", item.DayKey)
	}
	if toAPIItem(legacy, 20).HighWeight {
		t.Fatal("expected highWeight=false when upvoteCount 12 < threshold 20")
	}
}
