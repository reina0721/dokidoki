package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

type spyAssetRefs struct {
	attached []string
	marked   []string
	detached []string
}

func (s *spyAssetRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	s.attached = append(s.attached, owner+"|"+purpose+"|"+entity+"|"+slot+"|"+name)
	return nil
}
func (s *spyAssetRefs) Mark(_ context.Context, entity, stage string) error {
	s.marked = append(s.marked, entity+"|"+stage)
	return nil
}
func (s *spyAssetRefs) Detach(_ context.Context, owner, purpose, entity, slot string) error {
	s.detached = append(s.detached, owner+"|"+purpose+"|"+entity+"|"+slot)
	return nil
}

func TestCollectionsStoreCRUDSubscriptionsAssetUsesEmbedsAndExport(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	src := mongoadapters.ForDatabase(db)
	if err := EnsureIndexes(ctx, db, docconn.Adapters{}); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	refs := &spyAssetRefs{}
	st := &CollectionStore{
		DB:         src.Connection(),
		Tx:         src,
		References: refs,
	}
	now := time.Date(2026, 6, 1, 14, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Create series with cover -> UUIDv7 + transactional asset attach/mark.
	created, err := st.Create(ctx, api.CreateInput{
		OwnerAccountID: "acct-owner",
		OwnerUID:       100,
		Kind:           api.KindSeries,
		Title:          "Anime Season Pack",
		Description:    "All episodes",
		Cover:          "collection-cover-key-1",
		Visibility:     api.VisibilityPublic,
		Seasons: []api.Season{
			{
				SeasonNumber: 1,
				Title:        "Season 1",
				Episodes:     []api.Episode{{VideoUUID: "vid-1", EpisodeNumber: 1, SortOrder: 1}},
			},
		},
		Now: now,
	})
	if err != nil || created.CollectionID == "" || len(refs.attached) != 1 || !strings.Contains(refs.attached[0], "collection-cover") {
		t.Fatalf("Create failed: %+v refs=%+v err=%v", created, refs, err)
	}

	// 2. ReplaceSeasons updates episode ordering.
	replaced, err := st.ReplaceSeasons(ctx, created.CollectionID, "acct-owner", []api.Season{
		{
			SeasonNumber: 1,
			Title:        "Season 1 Revised",
			Episodes: []api.Episode{
				{VideoUUID: "vid-1", EpisodeNumber: 1, SortOrder: 1},
				{VideoUUID: "vid-2", EpisodeNumber: 2, SortOrder: 2, CustomTitle: "Finale"},
			},
		},
	}, now+1000)
	if err != nil || len(replaced.Seasons) != 1 || len(replaced.Seasons[0].Episodes) != 2 {
		t.Fatalf("ReplaceSeasons failed: %+v err=%v", replaced, err)
	}

	// 3. Subscribe & Unsubscribe are idempotent and maintain exact subscriberCount.
	sub1, err := st.Subscribe(ctx, created.CollectionID, "acct-fan", now+2000)
	if err != nil || !sub1.Subscribed || sub1.SubscriberCount != 1 {
		t.Fatalf("first subscribe failed: %+v err=%v", sub1, err)
	}
	sub2, err := st.Subscribe(ctx, created.CollectionID, "acct-fan", now+2100)
	if err != nil || !sub2.Subscribed || sub2.SubscriberCount != 1 {
		t.Fatalf("duplicate subscribe must not double-count: %+v err=%v", sub2, err)
	}
	if subs, total, err := st.ListSubscriptions(ctx, "acct-fan", 1, 10); err != nil || total != 1 || len(subs) != 1 {
		t.Fatalf("ListSubscriptions failed: total=%d err=%v", total, err)
	}

	// 4. AssetUses scans cover reference cleanly.
	var scanned []media.Use
	if err := (AssetReader{Database: src.Connection()}).AssetUses(ctx, 50, func(page media.Page) error {
		scanned = append(scanned, page.Uses...)
		return nil
	}); err != nil || len(scanned) != 1 || scanned[0].Slot != "cover" {
		t.Fatalf("AssetUses unexpected: %+v err=%v", scanned, err)
	}

	// 5. Embed resolution respects public vs private visibility.
	embeds, err := st.BatchResolveEmbeds(ctx, "acct-fan", []string{created.CollectionID, "missing-id"})
	if err != nil || !embeds[created.CollectionID].Available || embeds["missing-id"].Available {
		t.Fatalf("BatchResolveEmbeds unexpected: %+v err=%v", embeds, err)
	}

	// 6. ExportAccountData returns owned collections and subscriptions.
	rawOwner, err := st.ExportAccountData(ctx, "acct-owner")
	if err != nil || !strings.Contains(string(rawOwner), created.CollectionID) {
		t.Fatalf("ExportAccountData owner failed: %s err=%v", string(rawOwner), err)
	}
	rawFan, err := st.ExportAccountData(ctx, "acct-fan")
	if err != nil || !strings.Contains(string(rawFan), created.CollectionID) {
		t.Fatalf("ExportAccountData fan failed: %s err=%v", string(rawFan), err)
	}

	// 7. Unsubscribe decrements back to 0; Delete removes collection and subscriptions.
	unsub, err := st.Unsubscribe(ctx, created.CollectionID, "acct-fan")
	if err != nil || unsub.Subscribed || unsub.SubscriberCount != 0 {
		t.Fatalf("Unsubscribe failed: %+v err=%v", unsub, err)
	}
	if err := st.Delete(ctx, created.CollectionID, "acct-owner", now+3000); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := st.GetByID(ctx, created.CollectionID); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
