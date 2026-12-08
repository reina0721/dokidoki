package store

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type stubRuntimeCfg struct {
	raw []byte
}

func (s stubRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != libraryConfigNamespace || len(s.raw) == 0 {
		return nil, 0, false, nil
	}
	return s.raw, 1, true, nil
}

func TestLegacyItemNormalizationAndSlotKeys(t *testing.T) {
	legacy := favoriteItemDoc{
		FavoriteID: 7,
		VideoUUID:  "vid-legacy-1",
		VideoID:    1001,
		AddedAt:    1700000000000,
	}
	item := toAPIFavoriteItem(legacy)
	if item.TargetType != api.TargetVideo || item.TargetRef != "vid-legacy-1" || item.UpdatedAt != 1700000000000 || !item.Available {
		t.Fatalf("legacy item was not transparently treated as video: %+v", item)
	}
	if got := itemSlotKey(api.TargetVideo, "vid-1"); got != "vid-1" {
		t.Fatalf("video slot key must preserve raw videoUuid, got %q", got)
	}
	if got := itemSlotKey(api.TargetArticle, "art-1"); got != "article:art-1" {
		t.Fatalf("non-video slot key mismatch: %q", got)
	}
}

func TestMaxItemsPerFolderRuntimeCfgOverride(t *testing.T) {
	sDefault := New(nil)
	if got := sDefault.maxItemsPerFolder(context.Background()); got != defaultFavoriteMaxItems {
		t.Fatalf("default maxItemsPerFolder = %d, want %d", got, defaultFavoriteMaxItems)
	}
	sCustom := New(nil, Dependencies{RuntimeCfg: stubRuntimeCfg{raw: []byte(`{"favoriteMaxItems":250}`)}})
	if got := sCustom.maxItemsPerFolder(context.Background()); got != 250 {
		t.Fatalf("overridden maxItemsPerFolder = %d, want 250", got)
	}
}

func TestFavoritesStoreEndToEnd(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.favorites", Schema())
	st := New(ds)
	ctx := t.Context()

	f1, err := st.Create(ctx, api.CreateFolderInput{
		OwnerAccountID: "acct-owner",
		OwnerUID:       1,
		Title:          "Watchlist",
		Cover:          "covers/f1.png",
		Visibility:     api.VisibilityPublic,
		Now:            1000,
	})
	if err != nil || f1.FavoriteID != 1 {
		t.Fatalf("Create f1=%+v err=%v", f1, err)
	}
	f2, err := st.Create(ctx, api.CreateFolderInput{
		OwnerAccountID: "acct-owner",
		OwnerUID:       1,
		Title:          "Archive",
		Visibility:     api.VisibilityPublic,
		Now:            2000,
	})
	if err != nil || f2.FavoriteID != 2 {
		t.Fatalf("Create f2=%+v err=%v", f2, err)
	}

	title := "Great Article"
	if _, err := st.AddItem(ctx, api.UpsertItemInput{
		ActorAccountID: "acct-owner",
		ActorUID:       1,
		FavoriteID:     f1.FavoriteID,
		TargetType:     api.TargetArticle,
		TargetRef:      "art-1",
		Title:          &title,
		Now:            3000,
	}); err != nil {
		t.Fatalf("AddItem: %v", err)
	}

	subFolder, created, err := st.Subscribe(ctx, "acct-sub", 2, f1.FavoriteID, 4000)
	if err != nil || !created || subFolder.SubscriberCount != 1 {
		t.Fatalf("Subscribe=(%+v,%v,%v)", subFolder, created, err)
	}

	summary, err := st.BatchTransfer(ctx, api.BatchTransferInput{
		ActorAccountID:   "acct-owner",
		ActorUID:         1,
		Mode:             api.TransferModeCopy,
		SourceFavoriteID: f1.FavoriteID,
		TargetFavoriteID: f2.FavoriteID,
		Items:            []api.TransferItemRef{{TargetType: api.TargetArticle, TargetRef: "art-1"}},
		Now:              5000,
	})
	if err != nil || summary.TransferredCount != 1 {
		t.Fatalf("BatchTransfer=%+v err=%v", summary, err)
	}

	var uses []media.Use
	if err := (AssetReader{Store: ds}).AssetUses(ctx, 10, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	}); err != nil || len(uses) != 1 {
		t.Fatalf("AssetUses=%+v err=%v", uses, err)
	}

	raw, err := ExportAccountFavorites(ctx, ds, "acct-owner")
	if err != nil || len(raw) == 0 {
		t.Fatalf("ExportAccountFavorites err=%v len=%d", err, len(raw))
	}
}
