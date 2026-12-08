package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans native promotion creative covers for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.promotions.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if r.Store == nil {
			return nil
		}
		pageSize := int64(limit)
		if pageSize <= 0 {
			pageSize = 256
		}
		col := r.Store.Collection(colCampaigns)
		for skip := int64(0); ; skip += pageSize {
			var rows []struct {
				CampaignID string `store:"campaignId"`
				CoverKey   string `store:"coverKey"`
			}
			if err := col.Find(ctx, datastore.Gt("coverKey", ""), datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc("_id")},
				Skip:       skip,
				Limit:      pageSize,
				Projection: []string{"campaignId", "coverKey"},
			}, &rows); err != nil {
				return err
			}
			for _, row := range rows {
				if row.CampaignID == "" || row.CoverKey == "" {
					continue
				}
				if err := emit(media.Use{
					Entity:      "campaign/" + row.CampaignID,
					Slot:        "cover",
					Fingerprint: media.Fingerprint(row.CoverKey),
				}); err != nil {
					return err
				}
			}
			if int64(len(rows)) < pageSize {
				return nil
			}
		}
	})
}
