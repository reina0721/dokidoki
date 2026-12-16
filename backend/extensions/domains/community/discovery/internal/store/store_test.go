package store

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestDiscoveryStoreLifecycleAndBulkWrites(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.discovery", Schema())
	st := &DiscoveryStore{Store: ds}

	now := time.Now().UTC().Truncate(time.Second).UnixMilli()
	future := now + int64(24*time.Hour/time.Millisecond)

	// 1. Seeded partitions via BulkWrite UpdateOne upsert: L1 visible by default, L2 hidden for cold-start density.
	visibleParts, err := st.ListPartitions(ctx, false)
	if err != nil || len(visibleParts) != 6 {
		t.Fatalf("ListPartitions(visible-only) seeded: len=%d (want 6 L1) err=%v", len(visibleParts), err)
	}
	for _, vp := range visibleParts {
		if vp.Level != 1 || !vp.Visible {
			t.Fatalf("expected visible L1 partition, got %+v", vp)
		}
	}
	parts, err := st.ListPartitions(ctx, true)
	if err != nil || len(parts) != 18 {
		t.Fatalf("ListPartitions(includeHidden) seeded: len=%d (want 18) err=%v", len(parts), err)
	}
	ok, err := st.ValidatePartition(ctx, parts[0].Slug, "")
	if err != nil || !ok {
		t.Fatalf("ValidatePartition(%q): ok=%v err=%v", parts[0].Slug, ok, err)
	}

	// 2. Upsert item, record signals, exposures (BulkWrite ReplaceOne), hourly snapshots (BulkWrite ReplaceOne).
	item, err := st.UpsertItem(ctx, api.DiscoveryItem{
		Kind:            api.KindVideo,
		TargetID:        "vid-1",
		ShortCode:       "kv1",
		Title:           "Test Video",
		AuthorAccountID: "acc-author",
		AuthorUID:       1,
		Partition:       parts[0].Slug,
		Tags:            []string{"anime", "music"},
		YouthApproved:   true,
		PublishedAt:     now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("UpsertItem: %v", err)
	}
	gotByRef, err := st.GetItemByRef(ctx, api.KindVideo, "kv1")
	if err != nil || gotByRef.ItemKey != item.ItemKey {
		t.Fatalf("GetItemByRef: got=%+v err=%v", gotByRef, err)
	}

	if err := st.RecordSignal(ctx, api.Interaction{
		AccountID: "acc-viewer",
		Kind:      api.KindVideo,
		TargetID:  "vid-1",
		Signal:    api.SignalLike,
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("RecordSignal: %v", err)
	}
	reloaded, err := st.GetItem(ctx, api.KindVideo, "vid-1")
	if err != nil || reloaded.Likes != 1 {
		t.Fatalf("GetItem after like: likes=%d err=%v", reloaded.Likes, err)
	}

	if err := st.RecordExposures(ctx, []api.Exposure{
		{AccountID: "acc-viewer", ItemKey: item.ItemKey, ServedAt: now, ExpiresAt: future},
	}); err != nil {
		t.Fatalf("RecordExposures: %v", err)
	}
	expKeys, err := st.ListRecentExposures(ctx, "acc-viewer", now-1000)
	if err != nil || len(expKeys) != 1 || expKeys[0] != item.ItemKey {
		t.Fatalf("ListRecentExposures: keys=%v err=%v", expKeys, err)
	}

	if err := st.UpsertHourlySnapshots(ctx, []api.HourlySnapshot{
		{ItemKey: item.ItemKey, Kind: api.KindVideo, TargetID: "vid-1", Partition: parts[0].Slug, HourBucket: now, VelocityScore: 42.5, UpdatedAt: now},
	}); err != nil {
		t.Fatalf("UpsertHourlySnapshots: %v", err)
	}
	surging, err := st.ListSurgingSnapshots(ctx, api.KindVideo, parts[0].Slug, 0, 10)
	if err != nil || len(surging) != 1 || surging[0].VelocityScore != 42.5 {
		t.Fatalf("ListSurgingSnapshots: got=%+v err=%v", surging, err)
	}

	// 3. ReplaceBoardRankings inside WithinTx + ListRankings nested item.youthApproved filter.
	if err := st.ReplaceBoardRankings(ctx, api.BoardDaily, "", []api.RankingEntry{
		{Board: api.BoardDaily, Partition: "", Rank: 1, ItemKey: item.ItemKey, Kind: item.Kind, TargetID: item.TargetID, Score: 99, Item: reloaded, UpdatedAt: now},
	}); err != nil {
		t.Fatalf("ReplaceBoardRankings: %v", err)
	}
	ranks, total, err := st.ListRankings(ctx, api.RankingQuery{Board: api.BoardDaily, Partition: "", YouthOnly: true, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(ranks) != 1 {
		t.Fatalf("ListRankings: total=%d len=%d err=%v", total, len(ranks), err)
	}

	// 4. GeoItem + Precision 7 prefix query.
	geo, err := st.CreateGeoItem(ctx, api.GeoItem{
		Kind:            api.KindVideo,
		TargetID:        "vid-1",
		Title:           "Nearby Video",
		AuthorAccountID: "acc-author",
		AuthorUID:       1,
		Lat:             35.6812,
		Lng:             139.7671,
		YouthApproved:   true,
		CreatedAt:       now,
	})
	if err != nil {
		t.Fatalf("CreateGeoItem: %v", err)
	}
	nearby, err := st.QueryNearbyGeoItems(ctx, api.NearbyQuery{
		Cells:     []string{geo.GeoHash9[:7]},
		Precision: 7,
		YouthOnly: true,
		Limit:     10,
	})
	if err != nil || len(nearby) != 1 || nearby[0].GeoItemID != geo.GeoItemID {
		t.Fatalf("QueryNearbyGeoItems(p=7): got=%+v err=%v", nearby, err)
	}

	// 5. Cleanup account archives authored items & deletes user rows.
	if err := st.CleanupAccountData(ctx, "acc-author"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	archived, err := st.GetItem(ctx, api.KindVideo, "vid-1")
	if err != nil || archived.Status != api.ItemStatusArchived {
		t.Fatalf("expected archived status after cleanup, got=%+v err=%v", archived, err)
	}
}
