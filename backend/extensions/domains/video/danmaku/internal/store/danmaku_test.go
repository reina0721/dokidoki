package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type stubVideoResolver struct {
	videos map[string]ResolvedVideo
}

func (r stubVideoResolver) Resolve(_ context.Context, ref string) (ResolvedVideo, bool, error) {
	v, ok := r.videos[ref]
	return v, ok, nil
}

func TestPartFilterClauseBackwardCompatibility(t *testing.T) {
	// Part 1 (and default 0) must match legacy docs where partId is missing or 0.
	for _, p := range []int{0, 1} {
		clause := partFilterClause(p)
		if clause.Op != datastore.OpOr || len(clause.Children) != 3 {
			t.Fatalf("part %d: expected 3-branch legacy Or filter, got %#v", p, clause)
		}
	}
	// Part > 1 must match exact partId.
	clause2 := partFilterClause(2)
	if clause2.Op != datastore.OpEq || clause2.Field != "partId" || clause2.Value != 2 {
		t.Fatalf("part 2: expected exact match, got %#v", clause2)
	}
}

func TestCombineFilterPreservesIndependentOrClauses(t *testing.T) {
	combined := datastore.And(
		datastore.Eq("videoUuid", "vid-1"),
		partFilterClause(1),
		poolFilterClause(api.PoolStandard),
	)
	if combined.Op != datastore.OpAnd || len(combined.Children) != 3 {
		t.Fatalf("expected 3 clauses inside And, got %#v", combined)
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

func TestEmitBoundedQuotasEvictionAndBoundedLegacyHistoryDates(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.danmaku", Schema())
	vidUUID := "0194d000-0000-7000-8000-000000000001"
	st := &DanmakuStore{
		Store: ds,
		Resolver: stubVideoResolver{
			videos: map[string]ResolvedVideo{
				vidUUID: {VideoUUID: vidUUID, VideoID: 101, AuthorAccountID: "acct-author", Published: true},
			},
		},
	}

	baseTime := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Protected pool quota enforced via bounded probe and immune to standard pool eviction.
	if _, err := st.Emit(ctx, api.EmitInput{
		VideoRef:               vidUUID,
		PartID:                 1,
		AccountID:              "acct-author",
		UID:                    1,
		TimeSeconds:            1.0,
		Text:                   "Protected subtitle line",
		Color:                  "#FFFFFF",
		Mode:                   api.ModeBottom,
		FontSize:               api.FontMedium,
		Pool:                   api.PoolSubtitleProtected,
		PrivilegedPoolAllowed:  true,
		QuotasConfigured:       true,
		ProtectedQuotaPerVideo: 1,
		Now:                    baseTime,
	}); err != nil {
		t.Fatalf("first protected emit failed: %v", err)
	}
	if _, err := st.Emit(ctx, api.EmitInput{
		VideoRef:               vidUUID,
		PartID:                 1,
		AccountID:              "acct-author",
		UID:                    1,
		TimeSeconds:            2.0,
		Text:                   "Over quota protected",
		Color:                  "#FFFFFF",
		Mode:                   api.ModeBottom,
		FontSize:               api.FontMedium,
		Pool:                   api.PoolSubtitleProtected,
		PrivilegedPoolAllowed:  true,
		QuotasConfigured:       true,
		ProtectedQuotaPerVideo: 1,
		Now:                    baseTime + 100,
	}); !errors.Is(err, api.ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded on 2nd protected danmaku, got %v", err)
	}

	// 2. Standard pool bounded FIFO eviction keeps StandardPoolLimit=3 and never evicts protected pool!
	for i := 1; i <= 5; i++ {
		if _, err := st.Emit(ctx, api.EmitInput{
			VideoRef:          vidUUID,
			PartID:            1,
			AccountID:         "acct-viewer",
			UID:               2,
			TimeSeconds:       float64(i),
			Text:              fmt.Sprintf("std-%d", i),
			Color:             "#FFFFFF",
			Mode:              api.ModeScroll,
			FontSize:          api.FontMedium,
			Pool:              api.PoolStandard,
			StandardPoolLimit: 3,
			Now:               baseTime + int64(i)*1000,
		}); err != nil {
			t.Fatalf("standard emit #%d failed: %v", i, err)
		}
	}
	stdItems, err := st.List(ctx, api.RangeQuery{VideoRef: vidUUID, PartID: 1, Pool: api.PoolStandard})
	if err != nil || len(stdItems) != 3 {
		t.Fatalf("expected 3 standard items after FIFO eviction, got len=%d err=%v items=%+v", len(stdItems), err, stdItems)
	}
	if stdItems[0].Text != "std-3" || stdItems[1].Text != "std-4" || stdItems[2].Text != "std-5" {
		t.Fatalf("expected oldest std-1 & std-2 evicted, got %+v", stdItems)
	}
	protItems, err := st.List(ctx, api.RangeQuery{VideoRef: vidUUID, PartID: 1, Pool: api.PoolSubtitleProtected})
	if err != nil || len(protItems) != 1 {
		t.Fatalf("protected item must survive standard eviction, got len=%d err=%v", len(protItems), err)
	}

	// 3. Seed legacy rows without dayKey and verify ListHistoryDates folds recent legacy rows within maxLegacyHistoryDateScan.
	legacyDay := time.Date(2026, 7, 8, 9, 0, 0, 0, time.UTC).UnixMilli()
	if err := ds.Collection(DanmakuCollection).InsertOne(ctx, danmakuDoc{
		DanmakuID:   "legacy-no-daykey-1",
		VideoUUID:   vidUUID,
		VideoID:     101,
		PartID:      1,
		AccountID:   "acct-legacy",
		TimeSeconds: 3.0,
		Text:        "legacy",
		Color:       "#FFFFFF",
		Mode:        api.ModeScroll,
		FontSize:    api.FontMedium,
		CreatedAt:   legacyDay,
	}); err != nil {
		t.Fatalf("insert legacy doc: %v", err)
	}
	dates, err := st.ListHistoryDates(ctx, vidUUID, 1, 10)
	if err != nil {
		t.Fatalf("ListHistoryDates failed: %v", err)
	}
	if len(dates) != 2 || dates[0].Date != "2026-07-10" || dates[0].Count != 4 || dates[1].Date != "2026-07-08" || dates[1].Count != 1 {
		t.Fatalf("unexpected history dates: %+v", dates)
	}
}
