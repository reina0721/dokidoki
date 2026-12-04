package inventory

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"time"
)

func Report(s api.InventoryFacts, profiles, groups, videos media.Reader) maintenance.Retention {
	report := maintenance.Retention{ID: "assets", Version: 1, Explicit: true}
	report.Count = func(ctx context.Context, asOf time.Time) ([]maintenance.Tally, error) {
		facts, err := s.Tallies(ctx, asOf)
		if err != nil {
			return nil, err
		}
		for _, source := range []struct {
			id     string
			reader media.Reader
		}{{"profiles", profiles}, {"groups", groups}, {"videos", videos}} {
			missing, scanned, err := scanInventory(ctx, source.reader, s.Untracked)
			if err != nil {
				return nil, err
			}
			facts = append(facts, maintenance.Tally{Group: source.id, Class: "untracked", Count: missing}, maintenance.Tally{Group: source.id, Class: "scanned-slots", Count: scanned})
		}
		return facts, nil
	}
	return report
}

func scanInventory(ctx context.Context, source media.Reader, check func(context.Context, []media.Use) (int64, error)) (int64, int64, error) {
	var scanned, missing int64
	var failure error
	err := source.AssetUses(ctx, media.MaxPage, func(page media.Page) error {
		if failure != nil {
			return failure
		}
		if failure = ctx.Err(); failure != nil {
			return failure
		}
		if len(page.Uses) == 0 || len(page.Uses) > media.MaxPage || page.Offset != uint64(scanned) {
			failure = errors.New("asset inventory reader repeated or skipped a page")
			return failure
		}
		var count int64
		count, failure = check(ctx, page.Uses)
		if failure != nil {
			return failure
		}
		scanned += int64(len(page.Uses))
		missing += count
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	if failure != nil {
		return 0, 0, failure
	}
	if err = ctx.Err(); err != nil {
		return 0, 0, err
	}
	return missing, scanned, nil
}
