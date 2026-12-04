package mongoassets

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

type scripted func(context.Context, int, media.Visit) error

func (s scripted) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return s(ctx, limit, visit)
}

func TestInventoryRejectsRepeatedSkippedAndCyclicPagesWithoutPartialTotals(t *testing.T) {
	page := func(offset uint64) media.Page {
		return media.Page{Offset: offset, Uses: []media.Use{{Entity: "p", Slot: "avatar", Fingerprint: "fixed"}}}
	}
	for _, offsets := range [][]uint64{{0, 0}, {0, 1, 0}, {0, 2}, {2}} {
		var checked []uint64
		source := scripted(func(_ context.Context, _ int, visit media.Visit) error {
			for _, offset := range offsets {
				_ = visit(page(offset))
			}
			return nil
		})
		missing, n, err := scanInventory(t.Context(), source, func(context.Context, []media.Use) (int64, error) {
			checked = append(checked, uint64(len(checked)))
			return 1, nil
		})
		if err == nil || missing != 0 || n != 0 || len(checked) >= len(offsets) {
			t.Fatal("accepted invalid page progression", offsets, checked, err)
		}
	}
	pages := scripted(func(_ context.Context, _ int, v media.Visit) error {
		if err := v(page(0)); err != nil {
			return err
		}
		return v(page(1))
	})
	missing, total, err := scanInventory(t.Context(), pages, func(context.Context, []media.Use) (int64, error) { return 1, nil })
	if err != nil || missing != 2 || total != 2 {
		t.Fatal(missing, total, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err = scanInventory(ctx, pages, func(context.Context, []media.Use) (int64, error) { t.Fatal("canceled scan read state"); return 0, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestInventoryPageSizeBoundDoesNotCapTotalObservedSlots(t *testing.T) {
	var offsets []uint64
	source := scripted(func(ctx context.Context, limit int, visit media.Visit) error {
		return media.ReadPages(ctx, limit, func(p media.Page) error { offsets = append(offsets, p.Offset); return visit(p) }, func(emit func(media.Use) error) error {
			for range 2*media.MaxPage + 3 {
				if err := emit(media.Use{Entity: "e", Slot: "slot"}); err != nil {
					return err
				}
			}
			return nil
		})
	})
	_, total, err := scanInventory(t.Context(), source, func(_ context.Context, uses []media.Use) (int64, error) {
		if len(uses) > media.MaxPage {
			t.Fatal("oversized lookup")
		}
		return 0, nil
	})
	if err != nil || total != 259 || !slices.Equal(offsets, []uint64{0, 128, 256}) {
		t.Fatal(offsets, total, err)
	}
}
