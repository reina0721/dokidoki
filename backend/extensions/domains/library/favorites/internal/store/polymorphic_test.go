package store

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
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
	sDefault := New(nil, nil)
	if got := sDefault.maxItemsPerFolder(context.Background()); got != defaultFavoriteMaxItems {
		t.Fatalf("default maxItemsPerFolder = %d, want %d", got, defaultFavoriteMaxItems)
	}
	sCustom := New(nil, nil, Dependencies{RuntimeCfg: stubRuntimeCfg{raw: []byte(`{"favoriteMaxItems":250}`)}})
	if got := sCustom.maxItemsPerFolder(context.Background()); got != 250 {
		t.Fatalf("overridden maxItemsPerFolder = %d, want 250", got)
	}
}
